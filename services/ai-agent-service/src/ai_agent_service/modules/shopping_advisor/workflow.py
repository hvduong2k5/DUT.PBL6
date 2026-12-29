"""Route sensitive intents in code and execute validated Nova plans for live shopping."""
from __future__ import annotations

import asyncio
import re
from collections.abc import AsyncIterator
from urllib.parse import urlencode

from ...config import Settings
from ...integrations.models import Product
from ...observability import BUDGET_GATE, CHAT_TURNS, FAQ_REPAIRS
from ...platform.auth import Principal
from ...platform.budget_evidence import (
    ABSENT,
    is_affirmation,
    parse_budget_evidence,
    resolve_budget,
)
from ...platform.conversations import Conversation, ConversationStore
from ...platform.eligibility import (
    OUT_OF_STOCK,
    ProductEligibility,
    gateway_stock_checker,
)
from ...platform.gateway import ToolContext, ToolError, ToolGateway
from ...platform.knowledge import KnowledgeStore
from ...platform.runtime import BudgetExceeded, TurnState
from ...providers.llm import LLMRequest, Message, ProviderError, ToolSpec
from .agent import agent_turn
from .bundles import bundle, format_vnd
from .catalog_advice import budget_for, normalize
from .execution import execute_reads, safety_reply
from .needs import Needs, update_needs
from .product_advice import product_reply
from .seed import FAQ_FACTS

RULES = (
    "Bạn là trợ lý mua sắm của cửa hàng đặc sản OCOP Huế. Trả lời bằng tiếng Việt, "
    "ngắn gọn, thân thiện. Chỉ dùng thông tin trong mục [GROUNDING] cho giá, tồn kho, "
    "trạng thái đơn và phí vận chuyển; tuyệt đối không bịa sản phẩm, giá hay khuyến mãi. "
    "Không tự thêm giỏ hàng hay đặt đơn cho khách."
)

EXTRACT_SPEC = ToolSpec(
    name="extract_needs",
    description=(
        "Extract shopping needs (budget_vnd, recipient, occasion, tastes) "
        "from the conversation. Report budget_vnd EXACTLY as the user stated "
        "it, converting only with the unit the user wrote (k/nghin = 1000, "
        "trieu = 1000000, ty = 1000000000). Never round, repair or substitute "
        "a more plausible amount; if no amount is stated, omit budget_vnd."
    ),
    input_schema={
        "type": "object",
        "properties": {
            "budget_vnd": {"type": "integer"},
            "recipient": {"type": "string"},
            "occasion": {"type": "string"},
            "tastes": {"type": "array", "items": {"type": "string"}},
        },
    },
)

FAQ_HINTS = (
    "hạn sử dụng", "hạn dùng", "bảo quản", "khác nhau", "khác gì",
    "địa chỉ", "xưởng ở đâu", "làng nghề", "để được bao lâu",
)
ORDER_HINTS = ("đơn hàng", "đơn của", "đơn đâu", "giao chưa", "trạng thái đơn", "theo dõi đơn")
SHIPPING_HINTS = ("phí ship", "phí vận chuyển", "ship bao nhiêu", "phí giao", "vận chuyển bao nhiêu")
BASKET_HINTS = ("mua kèm", "đi kèm", "kèm gì", "gợi ý thêm")

ORDER_CODE_RE = re.compile(r"\b(?:DH\d{3,12}|ORD-[A-F0-9]{8}(?:-[A-F0-9]{4}){3}-[A-F0-9]{12})\b")
SKU_RE = re.compile(r"\b[A-Z]{2,}-[A-Z]+-\d+\b")
WEIGHT_RE = re.compile(r"(\d+(?:[.,]\d+)?)\s*(kg|g|gram)\b", re.IGNORECASE)
MONEY_RE = re.compile(r"(\d{1,3}(?:[.,]\d{3})+|\d{4,})(?=\s*(?:đ|₫|vnd|vnđ))", re.IGNORECASE)
MONEY_K_RE = re.compile(r"(\d+)\s*k\b", re.IGNORECASE)
PROVINCES = (
    "huế", "hà nội", "đà nẵng", "hồ chí minh", "sài gòn", "cần thơ", "hải phòng",
    "quảng nam", "quảng ngãi", "bình định", "khánh hòa", "nghệ an", "thanh hóa",
    "gia lai", "lâm đồng", "đắk lắk",
)


def extract_money(text: str) -> set[int]:
    amounts: set[int] = set()
    for match in MONEY_RE.finditer(text):
        amounts.add(int(match.group(1).replace(".", "").replace(",", "")))
    for match in MONEY_K_RE.finditer(text):
        amounts.add(int(match.group(1)) * 1000)
    return amounts


class _EphemeralMessages:
    """Store proxy: delegates everything except message persistence."""

    def __init__(self, inner: ConversationStore):
        self._inner = inner

    def __getattr__(self, name):
        return getattr(self._inner, name)

    def add_message(self, conversation_id, role, content, metadata=None):
        return None

    def list_messages(self, conversation_id):
        return []


def _filter_url(slots: dict) -> str:
    params = {}
    if slots.get("budget_vnd"):
        params["ngan-sach"] = slots["budget_vnd"]
    if slots.get("recipient"):
        params["nguoi-nhan"] = slots["recipient"]
    if slots.get("occasion"):
        params["dip"] = slots["occasion"]
    return "/danh-muc" + ("?" + urlencode(params) if params else "")


class ShoppingAdvisor:
    def __init__(self, llm, gateway: ToolGateway, knowledge: KnowledgeStore,
                 settings: Settings, recommendations=None, eligibility=None,
                 run_recorder=None):
        self.llm = llm
        self.gateway = gateway
        self.knowledge = knowledge
        self.settings = settings
        self.recommendations = recommendations
        self.eligibility = eligibility or ProductEligibility()
        self.run_recorder = run_recorder

    # -- public entry ------------------------------------------------------
    async def turn_events(
        self,
        store: ConversationStore,
        conv: Conversation,
        principal: Principal,
        user_text: str,
        authorization: str | None = None,
    ) -> AsyncIterator[dict]:
        # Consent (chat-history use): a logged-in customer who has not given
        # it chats fully functionally, but their messages are not persisted —
        # the session keeps only its working slots (see _EphemeralMessages).
        if principal.customer_id:
            consented = await asyncio.to_thread(
                store.get_history_consent, principal.customer_id
            )
            if not consented:
                store = _EphemeralMessages(store)
        run_id = (
            await asyncio.to_thread(self.run_recorder.start, conv.id)
            if self.run_recorder
            else None
        )
        ctx = ToolContext(
            customer_id=principal.customer_id, authorization=authorization, run_id=run_id
        )
        state = TurnState(
            max_steps=self.settings.max_steps, max_tool_calls=self.settings.max_tool_calls
        )
        await asyncio.to_thread(store.add_message, conv.id, "user", user_text)
        run_status = "completed"
        run_error = None
        try:
            async for event in self._dispatch(store, conv, principal, ctx, state, user_text):
                yield event
        except (ProviderError, TimeoutError):
            run_status = "degraded"
            run_error = "llm_unavailable"
            CHAT_TURNS.labels(outcome="llm_error").inc()
            slots = await asyncio.to_thread(store.get_slots, conv.id)
            yield {
                "type": "error",
                "code": "llm_unavailable",
                "message": "Dạ, hệ thống tư vấn đang bận. Anh/chị xem tạm danh mục sản phẩm nhé ạ.",
                "fallback_url": _filter_url(slots),
            }
        except (ToolError, BudgetExceeded):
            run_status = "degraded"
            run_error = "tool_unavailable"
            CHAT_TURNS.labels(outcome="tool_error").inc()
            slots = await asyncio.to_thread(store.get_slots, conv.id)
            yield {
                "type": "error",
                "code": "tool_unavailable",
                "message": "Dạ, em chưa tra cứu được dữ liệu lúc này. Anh/chị dùng bộ lọc sản phẩm giúp em nhé ạ.",
                "fallback_url": _filter_url(slots),
            }
        except Exception as exc:
            run_status = "failed"
            run_error = type(exc).__name__
            raise
        finally:
            if self.run_recorder and run_id:
                await asyncio.to_thread(
                    self.run_recorder.finish,
                    run_id,
                    run_status,
                    state.steps,
                    state.tool_calls,
                    run_error,
                    state.tokens_in,
                    state.tokens_out,
                )

    # -- routing -----------------------------------------------------------
    async def _dispatch(self, store, conv, principal, ctx, state, user_text):
        low = user_text.lower()
        if self.settings.catalog_advisor:
            state.step()
            ctx.allowed_tools = frozenset()
            if self.settings.agentic_chat and not self.settings.fixtures_mode:
                async for event in agent_turn(self, store, conv, principal, ctx, state, user_text):
                    yield event
                return
            blocked = safety_reply(low)
            if blocked:
                async for event in self._emit_reply(store, conv, blocked, "clarification"):
                    yield event
                return
        if not self.settings.catalog_advisor and any(hint in low for hint in FAQ_HINTS):
            results = await self.knowledge.search(user_text, 3)
            if results:
                async for event in self._faq_reply(store, conv, user_text, results):
                    yield event
                return
        code_match = ORDER_CODE_RE.search(user_text.upper())
        if code_match or any(hint in low for hint in ORDER_HINTS):
            async for event in self._order_reply(store, conv, principal, ctx, state,
                                                 user_text, code_match):
                yield event
            return
        if self.settings.catalog_advisor and any(hint in low for hint in SHIPPING_HINTS):
            reply = "Phí giao hàng sẽ được tính ở bước thanh toán dựa trên địa chỉ nhận và kiện hàng."
            async for event in self._emit_reply(store, conv, reply, "shipping_fee"):
                yield event
            return
        if any(hint in low for hint in SHIPPING_HINTS):
            async for event in self._shipping_reply(store, conv, ctx, state, user_text):
                yield event
            return
        if self.settings.catalog_advisor:
            if any(hint in low for hint in (*BASKET_HINTS, "mua cùng", "ăn kèm")):
                async for event in self._live_basket(store, conv, ctx, state, user_text):
                    yield event
                return
            async for event in self._live_catalog(store, conv, ctx, state, user_text):
                yield event
            return
        if any(hint in low for hint in BASKET_HINTS) and self.recommendations is not None:
            async for event in self._basket_reply(store, conv, user_text):
                yield event
            return
        async for event in self._shopping(store, conv, principal, ctx, state, user_text):
            yield event

    # -- shared helpers ----------------------------------------------------
    async def _compose(self, store, conv, grounding: str, user_text: str,
                       extra_rules: str = "") -> str:
        stored_messages = await asyncio.to_thread(store.list_messages, conv.id)
        history = [
            Message(role=m.role, content=m.content)
            for m in stored_messages
            if m.role in ("user", "assistant")
        ][-6:]
        if not history or history[-1].content != user_text:
            history.append(Message(role="user", content=user_text))
        request = LLMRequest(
            messages=history,
            system_prompt=RULES + extra_rules + "\n[GROUNDING]\n" + grounding,
        )
        response = await asyncio.wait_for(
            self.llm.generate(request), timeout=self.settings.llm_timeout_seconds
        )
        return response.content

    def _check_grounding(self, reply: str, grounding: str, extra_allowed: set[int]) -> bool:
        allowed = extract_money(grounding) | extra_allowed
        return all(amount in allowed for amount in extract_money(reply))

    async def _emit_reply(self, store, conv, reply: str, intent: str, extra: dict | None = None):
        await asyncio.to_thread(store.add_message, conv.id, "assistant", reply)
        CHAT_TURNS.labels(outcome=intent).inc()
        for i in range(0, len(reply), 48):
            yield {"type": "token", "text": reply[i:i + 48]}
        done = {"type": "done", "intent": intent}
        if extra:
            done.update(extra)
        yield done

    # -- FAQ ---------------------------------------------------------------
    async def _faq_reply(self, store, conv, user_text, results):
        grounding = "\n".join(f"- {chunk.content}" for chunk in results)
        reply = await self._compose(
            store, conv, grounding, user_text,
            extra_rules=(
                " Trình bày đủ các điều kiện, hướng dẫn liên quan trực tiếp "
                "tới câu hỏi có trong [GROUNDING]; không bỏ sót điều kiện nào."
            ),
        )
        if not self._check_grounding(reply, grounding, set()):
            reply = results[0].content
        reply = self._repair_faq_coverage(reply, results[0].document_title, user_text)
        citations = sorted({chunk.document_title for chunk in results})
        await asyncio.to_thread(store.add_message, conv.id, "assistant", reply)
        CHAT_TURNS.labels(outcome="faq").inc()
        for i in range(0, len(reply), 48):
            yield {"type": "token", "text": reply[i:i + 48]}
        yield {"type": "citations", "items": citations}
        yield {"type": "done", "intent": "faq"}

    def _repair_faq_coverage(self, reply: str, document_title: str, user_text: str) -> str:
        """Deterministic completeness repair (docs ch. 12/14, dot 1.7).

        When a FAQ document declares critical facts, and the composed
        reply drops one that the question actually asks about, append
        the source-backed sentence from the fact declaration. This
        repairs omissions only: it never rewrites the model's answer
        and never adds information the source does not state.
        """
        entry = FAQ_FACTS.get(document_title)
        if not entry:
            return reply
        question = user_text.lower()
        lowered = reply.lower()
        missing = [
            fact
            for fact in entry["facts"]
            if fact["critical"]
            and any(keyword in question for keyword in fact["when"])
            and not any(phrase.lower() in lowered for phrase in fact["any_of"])
        ]
        if not missing:
            return reply
        for fact in missing:
            FAQ_REPAIRS.labels(fact_id=fact["fact_id"]).inc()
        additions = " ".join(fact["append"] for fact in missing)
        return reply.rstrip() + f"\n\nL\u01b0u \u00fd th\u00eam t\u1eeb c\u1eeda h\u00e0ng: {additions}"

    # -- order status --------------------------------------------------------
    async def _order_reply(self, store, conv, principal, ctx, state, user_text, code_match):
        if principal.is_guest:
            reply = (
                "Dạ, tra cứu trạng thái đơn hàng cần anh/chị đăng nhập bằng đúng tài khoản "
                "đã đặt đơn. Anh/chị đăng nhập rồi gửi em mã đơn, em kiểm tra ngay ạ."
            )
            async for event in self._emit_reply(store, conv, reply, "order_status",
                                                {"needs_login": True}):
                yield event
            return
        code = code_match.group(0) if code_match else None
        if not code:
            reply = ("Bạn gửi mã đơn ORD-… từ trang đơn hàng để mình tra cứu nhé."
                     if self.settings.catalog_advisor else
                     "Dạ, anh/chị cho em xin mã đơn hàng (ví dụ DH1001) để em tra cứu ạ.")
            async for event in self._emit_reply(store, conv, reply, "order_status"):
                yield event
            return
        if self.settings.catalog_advisor:
            if not ctx.authorization or not ctx.customer_id:
                async for event in self._emit_reply(store, conv, "Bạn đăng nhập để tra cứu đơn nhé.",
                                                     "order_status", {"needs_login": True}):
                    yield event
                return
            ctx.allowed_tools = frozenset({"get_order_status"})
            state.step()
        result = await state.call_tool(
            self.gateway, "get_order_status", {"order_id": code}, ctx
        )
        if not result.get("found"):
            reply = (
                f"Dạ, em không tìm thấy đơn hàng với mã {code} trong tài khoản của anh/chị. "
                "Anh/chị kiểm tra lại mã đơn giúp em nhé ạ."
            )
            async for event in self._emit_reply(store, conv, reply, "order_status"):
                yield event
            return
        if self.settings.catalog_advisor:
            status = result.get("status")
            known = {
                "PENDING_PAYMENT": "chờ thanh toán", "PAYMENT_FINALIZING": "đang xử lý thanh toán",
                "PAID": "đã thanh toán", "CONFIRMED_COD": "đã xác nhận COD",
                "PROCESSING": "đang xử lý", "PACKED": "đã đóng gói", "SHIPPED": "đang giao",
                "DELIVERY_FAILED": "giao không thành công", "DELIVERED": "đã giao",
                "COMPLETED": "đã hoàn thành", "CANCELLED_TIMEOUT": "đã hủy do quá hạn",
                "CANCELLED_BY_USER": "khách đã hủy", "CANCELLED_BY_ADMIN": "cửa hàng đã hủy",
            }
            reply = (f"Đơn {code} hiện {known[status]}." if status in known else
                     "Mình chưa xác nhận được trạng thái. Bạn xem chi tiết trong trang đơn hàng nhé.")
            async for event in self._emit_reply(store, conv, reply, "order_status"):
                yield event
            return
        eta = f"; dự kiến giao: {result['eta']}" if result.get("eta") else ""
        grounding = (
            f"- Đơn {result['order_id']}: trạng thái {result['status']}; "
            f"{result['summary']}{eta}"
        )
        reply = await self._compose(store, conv, grounding, user_text)
        if not self._check_grounding(reply, grounding, set()):
            reply = grounding.lstrip("- ")
        async for event in self._emit_reply(store, conv, reply, "order_status"):
            yield event

    # -- shipping fee --------------------------------------------------------
    async def _shipping_reply(self, store, conv, ctx, state, user_text):
        low = user_text.lower()
        province = next((p for p in PROVINCES if p in low), None)
        if not province:
            reply = "Dạ, anh/chị cho em biết tỉnh/thành nhận hàng để em tính phí vận chuyển ạ."
            async for event in self._emit_reply(store, conv, reply, "shipping_fee"):
                yield event
            return
        weight = 500
        match = WEIGHT_RE.search(low)
        if match:
            value = float(match.group(1).replace(",", "."))
            weight = int(value * 1000) if match.group(2).lower() == "kg" else int(value)
        result = await state.call_tool(
            self.gateway,
            "estimate_shipping",
            {"province": province, "weight_grams": weight},
            ctx,
        )
        if not result.get("available", True):
            reply = (
                "Dạ, phí vận chuyển chính xác cần địa chỉ nhận hàng đầy đủ và kích thước "
                "kiện hàng. Hệ thống sẽ tính lại tại bước thanh toán; em không đưa ra mức phí "
                "ước lượng khi chưa đủ dữ liệu để tránh báo sai ạ."
            )
            async for event in self._emit_reply(store, conv, reply, "shipping_fee"):
                yield event
            return
        grounding = (
            f"- Phí vận chuyển tới {province}: {format_vnd(result['fee_vnd'])}; "
            f"thời gian dự kiến {result['eta_days']} ngày qua {result['carrier']} "
            f"(ước tính cho gói hàng {weight}g)"
        )
        reply = await self._compose(store, conv, grounding, user_text)
        if not self._check_grounding(reply, grounding, set()):
            reply = grounding.lstrip("- ")
        async for event in self._emit_reply(store, conv, reply, "shipping_fee"):
            yield event

    # -- basket recommendations ---------------------------------------------
    async def _basket_reply(self, store, conv, user_text):
        skus = SKU_RE.findall(user_text.upper())
        if not skus:
            reply = (
                "Dạ, anh/chị đang xem hoặc đã chọn sản phẩm nào rồi ạ? "
                "Cho em xin mã sản phẩm (SKU), em gợi ý món mua kèm phù hợp ngay."
            )
            async for event in self._emit_reply(store, conv, reply, "basket"):
                yield event
            return
        slots = await asyncio.to_thread(store.get_slots, conv.id)
        products = await self.recommendations.basket(
            skus, 4, budget_vnd=slots.get("budget_vnd")
        )
        if not products:
            reply = (
                "Dạ, các món thường mua kèm với sản phẩm này hiện chưa có món nào "
                "còn hàng phù hợp. Anh/chị xem thêm trong danh mục giúp em nhé ạ."
            )
            async for event in self._emit_reply(store, conv, reply, "basket"):
                yield event
            return
        cards = [
            {**p.public_dict(), "url": f"/products/{p.id}"} for p in products
        ]
        names = ", ".join(p.name for p in products)
        reply = f"Dạ, với sản phẩm anh/chị đã chọn, em gợi ý mua kèm: {names}. Đây là các món thường được chọn cùng nhau ạ."
        await asyncio.to_thread(store.add_message, conv.id, "assistant", reply)
        CHAT_TURNS.labels(outcome="basket").inc()
        for i in range(0, len(reply), 48):
            yield {"type": "token", "text": reply[i:i + 48]}
        yield {"type": "product_cards", "cards": cards}
        yield {"type": "done", "intent": "basket"}

    # -- main shopping path ---------------------------------------------------
    async def _shopping(self, store, conv, principal, ctx, state, user_text):
        slots = await asyncio.to_thread(store.get_slots, conv.id)
        stored_messages = await asyncio.to_thread(store.list_messages, conv.id)
        history_users = [
            m.content for m in stored_messages if m.role == "user"
        ]
        if not history_users:
            history_users = [user_text]
        extraction = await asyncio.wait_for(
            self.llm.generate(
                LLMRequest(
                    messages=[Message(role="user", content="\n".join(history_users))],
                    tools=[EXTRACT_SPEC],
                )
            ),
            timeout=self.settings.llm_timeout_seconds,
        )
        model_budget = None
        if extraction.tool_calls:
            new_slots = extraction.tool_calls[0].arguments
            # The model's budget is a claim, not a fact: it is set aside
            # here and decided by the evidence gate below (docs ch. 14).
            # (An injected "giá ... là 1.000đ" must never become the budget.)
            raw_budget = new_slots.pop("budget_vnd", None)
            if raw_budget is not None:
                try:
                    model_budget = int(raw_budget)
                except (TypeError, ValueError):
                    model_budget = None
            for key, value in new_slots.items():
                if value in (None, "", []):
                    continue
                if key == "tastes" and isinstance(slots.get("tastes"), list):
                    slots["tastes"] = sorted(set(slots["tastes"]) | set(value))
                else:
                    slots[key] = value
        evidence = parse_budget_evidence(
            history_users,
            budget_requested=int(slots.get("_clarifications", 0)) > 0
            or "_budget_candidate" in slots,
        )
        budget, decision = resolve_budget(evidence, model_budget, history_users)
        pending = slots.pop("_budget_candidate", None)
        if pending is not None and budget is None:
            # A candidate lives for exactly one following user message
            # (docs ch. 14, dot 1.7): new budget evidence has already
            # won inside resolve_budget; a direct affirmation as the
            # immediately following message confirms it; anything else
            # lets it expire.
            if (
                pending.get("created_user_index", -1) + 1 == len(history_users) - 1
                and is_affirmation(history_users[-1])
            ):
                budget = int(pending["amount"])
                decision = "candidate_confirmed"
        if budget is None and evidence.status == ABSENT and slots.get("budget_vnd"):
            # A budget committed earlier — by evidence or by candidate
            # confirmation — is not re-litigated on a later turn that
            # carries no budget statement of its own. (Corrections and
            # contradictions still win: they produce non-ABSENT
            # evidence, handled above.)
            budget = int(slots["budget_vnd"])
            decision = "previously_committed"
        BUDGET_GATE.labels(decision=decision).inc()
        if budget is not None:
            slots["budget_vnd"] = budget
        else:
            slots.pop("budget_vnd", None)
            if decision == "model_candidate" and model_budget is not None:
                slots["_budget_candidate"] = {
                    "amount": model_budget,
                    "created_user_index": len(history_users) - 1,
                    "status": "pending",
                }
        slots["_budget_source"] = {
            "decision": decision,
            "status": evidence.status,
            "message_index": evidence.message_index,
            "text": evidence.source_text,
        }
        await asyncio.to_thread(store.set_slots, conv.id, slots)

        missing = []
        if not slots.get("budget_vnd"):
            missing.append("ngân sách dự kiến khoảng bao nhiêu")
        if not slots.get("recipient"):
            missing.append("món quà này tặng ai")
        clarifications = int(slots.get("_clarifications", 0))
        if missing and clarifications < 2:
            slots["_clarifications"] = clarifications + 1
            await asyncio.to_thread(store.set_slots, conv.id, slots)
            known = f" quà {slots['occasion']}" if slots.get("occasion") else ""
            candidate = slots.get("_budget_candidate")
            if candidate and not slots.get("budget_vnd"):
                reply = (
                    f"Dạ, anh/chị có nhắc tới {format_vnd(candidate['amount'])} — "
                    "đó có phải ngân sách mua quà lần này không ạ?"
                )
                if not slots.get("recipient"):
                    reply += " Và món quà này tặng ai ạ?"
            else:
                reply = (
                    f"Dạ, em sẵn sàng tư vấn{known} cho anh/chị. Để gợi ý đúng ý nhất, "
                    f"anh/chị cho em biết thêm: {' và '.join(missing)} ạ?"
                )
            async for event in self._emit_reply(store, conv, reply, "clarification"):
                yield event
            return

        query = " ".join(
            [user_text]
            + list(slots.get("tastes") or [])
            + ([slots["occasion"]] if slots.get("occasion") else [])
        )
        result = await state.call_tool(
            self.gateway,
            "search_products",
            {
                "query": query,
                "max_price_vnd": slots.get("budget_vnd"),
                "limit": 5,
            },
            ctx,
        )
        async for event in self._present(store, conv, ctx, state, user_text, slots, result):
            yield event

    async def _live_basket(self, store, conv, ctx, state, user_text):
        slots = await asyncio.to_thread(store.get_slots, conv.id)
        total = bool(re.search(r"\b(tổng|cả hai|gồm cả|tính cả)\b", user_text, re.I))
        statement = re.sub(r"\btổng(?: cộng)?\s+(?=\d)", "ngân sách ", user_text, flags=re.I)
        budget, decision = budget_for(statement, {})
        if decision in ("invalid_blocked", "ambiguous_clarify") or budget == 0 or (total and budget is None):
            async for event in self._emit_reply(
                store, conv, "Bạn muốn chi tối đa bao nhiêu cho món mua kèm?", "clarification"
            ):
                yield event
            return
        # Reuse an unambiguous single selection only for a direct follow-up.
        follow_up = re.fullmatch(
            r"(?:(?:minh|toi|nen|co|the|vay|thi|ban|giup) )*"
            r"(?:mua kem|kem gi|an kem|mua cung|goi y them|di kem)"
            r"(?: (?:mon|gi|nao|nua|duoc|khong|nhi|voi|no|nay|duoi|toi da|\d+k?))*",
            normalize(user_text),
        )
        ctx.allowed_tools = frozenset({"basket_advice"})
        ctx.question = user_text
        state.step()
        result = await state.call_tool(
            self.gateway, "basket_advice",
            {"previous_product": slots.get("single_product") if follow_up else None}, ctx,
        )
        if result.get("clarify"):
            async for event in self._emit_reply(
                store, conv, "Bạn muốn mua kèm với món nào? Cho mình tên đầy đủ của một món nhé.",
                "clarification",
            ):
                yield event
            return
        if total:
            budget -= result["anchor"]["price_vnd"]
            if budget <= 0:
                async for event in self._emit_reply(
                    store, conv, "Ngân sách chưa đủ để mua thêm món khác.", "clarification"
                ):
                    yield event
                return
            result["remaining"] = budget
        slots["single_product"] = result["anchor"]["id"]
        await asyncio.to_thread(store.set_slots, conv.id, slots)
        ctx.allowed_tools = frozenset({"check_stock"})
        state.step()
        async for event in self._present(
            store, conv, ctx, state, user_text, {"budget_vnd": budget}, result
        ):
            yield event

    async def _live_catalog(self, store, conv, ctx, state, user_text):
        slots = await asyncio.to_thread(store.get_slots, conv.id)
        needs, question = update_needs(user_text, slots)
        if not question:
            result = await execute_reads(self, ctx, state, user_text, needs)
            question = result.get("question")
        slots = needs.model_dump()
        await asyncio.to_thread(store.set_slots, conv.id, slots)
        if question:
            async for event in self._emit_reply(store, conv, question, "clarification"):
                yield event
            return
        async for event in self._present(store, conv, ctx, state, user_text, slots, result):
            yield event

    async def _catalog_reply(self, store, conv, user_text, slots, available):
        first = available[0]
        slots["last_price"] = first["price_vnd"]
        slots["single_product"] = first["id"] if len(available) == 1 else None
        await asyncio.to_thread(store.set_slots, conv.id, slots)
        if "it ngot" in normalize(user_text) and "ít ngọt" not in first["description"].lower():
            return ("Mình chưa có số liệu về lượng đường để so sánh độ ngọt. "
                    "Bạn có thể xem thành phần của từng món dưới đây.")
        if len(available) == 1:
            return (f"{first['name']} có giá {format_vnd(first['price_vnd'])}, "
                    f"hiện còn {first['stock']} sản phẩm.")
        low = min(p["price_vnd"] for p in available)
        high = max(p["price_vnd"] for p in available)
        prices = format_vnd(low) if low == high else f"từ {format_vnd(low)} đến {format_vnd(high)}"
        return f"Mình tìm được {len(available)} lựa chọn còn hàng, giá {prices}."

    async def _present(self, store, conv, ctx, state, user_text, slots, result):
        raw_products = result["products"]
        multi = len(result.get("groups", [])) > 1
        # Every Product Card passes the unified eligibility layer (docs
        # ch. 13). Bundles apply the budget after checking stock so we can
        # explain shortfalls without ever emitting unaffordable cards.
        candidates = [
            Product(
                id=p["id"], sku=p["sku"], name=p["name"],
                price_vnd=p["price_vnd"], status="published",
                description=p.get("description", ""),
            )
            for p in raw_products
        ]
        check = gateway_stock_checker(self.gateway, ctx, state)
        outcome = await self.eligibility.filter(
            candidates,
            budget_vnd=None if multi or ctx.product_mode=="follow" else slots.get("budget_vnd"),
            check_stock=check,
            source="shopping",
            fatal=(BudgetExceeded,),
        )
        available = [
            {
                "id": e.product.id, "sku": e.product.sku, "name": e.product.name,
                "price_vnd": e.product.price_vnd,
                "description": e.product.description, "stock": e.available,
            }
            for e in outcome.eligible
        ]
        # Only verified out-of-stock products are named as such; SKUs whose
        # stock could not be verified are dropped silently, never labelled
        # "tạm hết hàng".
        sold_out = [
            {"name": p.name, "price_vnd": p.price_vnd}
            for p in outcome.rejected_products(candidates, OUT_OF_STOCK)
        ]

        citations: list[str] = []
        context_lines: list[str] = []
        if slots.get("occasion"):
            chunks = await self.knowledge.search(
                f"quà {slots['occasion']} tặng {slots.get('recipient', '')}", 2
            )
            for chunk in chunks:
                context_lines.append(f"- Gợi ý thêm: {chunk.content}")
                if chunk.document_title not in citations:
                    citations.append(chunk.document_title)

        if multi:
            state.step()
            verified = {p["sku"]: p for p in available}
            groups = [[verified[sku] for sku in group if sku in verified] for group in result["groups"]]
            reply, available = bundle(Needs.model_validate(slots), groups)
            if not available:
                async for event in self._emit_reply(store, conv, reply, "clarification"):
                    yield event
                return
        expected = 2 if ctx.compare else len(ctx.product_refs) if ctx.product_mode == "follow" else 0
        if expected and len(available) != expected:
            reply = "Mình chưa xác nhận được đủ các món vừa xem còn hàng. Bạn chọn lại sản phẩm giúp mình nhé."
            async for event in self._emit_reply(store, conv, reply, "clarification"):
                yield event
            return
        if not available:
            budget_text = (
                f" trong ngân sách {format_vnd(slots['budget_vnd'])}"
                if slots.get("budget_vnd")
                else ""
            )
            reply = (
                f"Dạ, hiện em chưa tìm thấy sản phẩm phù hợp còn hàng{budget_text}. "
                "Anh/chị xem danh mục đã lọc sẵn theo nhu cầu của mình nhé ạ."
            )
            if self.settings.catalog_advisor:
                reply = (f"Mình chưa tìm được món phù hợp còn hàng{budget_text}. "
                         "Bạn có thể đổi loại sản phẩm hoặc đưa ra mức giá khác nhé.")
            await asyncio.to_thread(store.add_message, conv.id, "assistant", reply)
            CHAT_TURNS.labels(outcome="shopping_fallback").inc()
            for i in range(0, len(reply), 48):
                yield {"type": "token", "text": reply[i:i + 48]}
            yield {
                "type": "done",
                "intent": "shopping",
                "fallback_url": "/products" if self.settings.catalog_advisor else _filter_url(slots),
            }
            return

        if self.settings.catalog_advisor:
            if self.settings.agentic_chat and not multi and not result.get("anchor"):
                verified = {p["sku"]: p for p in available}
                rows = [{**p, **verified[p["sku"]]} for p in raw_products if p["sku"] in verified][:4]
                if ctx.product_mode != "follow":
                    slots["product_refs"] = [[p["id"], p["sku"]] for p in rows]
                    slots.pop("product_focus", None)
                reply, available = await product_reply(self, state, user_text, ctx, rows, slots)
                if available:
                    slots["last_price"] = available[0]["price_vnd"]
                    slots["single_product"] = available[0]["id"] if len(available) == 1 else None
                await asyncio.to_thread(store.set_slots, conv.id, slots)
            elif result.get("anchor"):
                reply = "Bạn có thể chọn thêm một trong các món đang còn hàng dưới đây."
                if "remaining" in result:
                    reply = (f"Sau khi tính {format_vnd(result['anchor']['price_vnd'])} cho "
                             f"{result['anchor']['name']}, bạn còn {format_vnd(result['remaining'])}. "
                             + reply)
            elif not multi:
                reply = await self._catalog_reply(store, conv, user_text, slots, available)
        else:
            lines = [
                f"- {p['name']} — {format_vnd(p['price_vnd'])} — còn {p['stock']} sản phẩm"
                for p in available
            ]
            lines += [
                f"- {p['name']} — {format_vnd(p['price_vnd'])} — tạm hết hàng" for p in sold_out
            ]
            grounding = "\n".join(lines + context_lines)
            reply = await self._compose(store, conv, grounding, user_text)
            allowed = {p["price_vnd"] for p in raw_products}
            if slots.get("budget_vnd"):
                allowed.add(slots["budget_vnd"])
            if not self._check_grounding(reply, grounding, allowed):
                reply = (
                    "Dạ, em gợi ý các sản phẩm còn hàng và phù hợp nhu cầu của anh/chị:\n"
                    + "\n".join(lines[: len(available)])
                    + "\nAnh/chị muốn xem kỹ sản phẩm nào ạ?"
                )
                CHAT_TURNS.labels(outcome="grounding_fallback").inc()
        details = {p["id"]: p for p in raw_products}
        cards = [
            {
                **{k: p[k] for k in ("id", "sku", "name", "price_vnd")},
                # Catalog marketing copy is search evidence, never agent prose.
                "description": "" if self.settings.catalog_advisor else p["description"],
                "stock": p["stock"],
                "url": details[p["id"]].get("url") or f"/products/{p['id']}",
                **({"thumbnail_url": details[p["id"]]["thumbnail_url"]}
                   if details[p["id"]].get("thumbnail_url") else {}),
            }
            for p in available
        ]
        await asyncio.to_thread(
            store.add_message,
            conv.id,
            "assistant",
            reply,
            {"product_ids": [p["id"] for p in available]},
        )
        CHAT_TURNS.labels(outcome="shopping").inc()
        for i in range(0, len(reply), 48):
            yield {"type": "token", "text": reply[i:i + 48]}
        yield {"type": "product_cards", "cards": cards}
        if citations:
            yield {"type": "citations", "items": citations}
        yield {"type": "done", "intent": "shopping"}
