"""Bounded shopping assistant. Only server-verified facts are rendered to customers."""

from __future__ import annotations

import asyncio
import re

from ...platform.gateway import ToolError
from .account_reads import ORDER_READS, PRIVATE, STATES
from .bundles import format_vnd
from .catalog_advice import budget_for, normalize
from .execution import safety_reply
from .flavours import classify
from .turn_plan import (
    CART,
    CODE,
    DETAIL,
    FAQ,
    HISTORY,
    LIST,
    POINTS,
    TRACE,
    TRACK,
    VOUCHERS,
    WRITE,
    Options,
    blocked,
    choose,
    clean,
    options,
    redacted,
)

LOGIN = "Bạn đăng nhập bằng tài khoản đã mua hàng nhé. Sau đó mình có thể tra cứu cho bạn mà không cần nhập mã đơn."
HELP = "Mình có thể tìm và so sánh đặc sản, xem giỏ hàng, mã giảm giá hoặc tra đơn của bạn. Bạn muốn xem mục nào?"
UNAVAILABLE = "Mình chưa tra cứu được lúc này. Bạn thử lại sau ít phút nhé."
NOT_FOUND = (
    "Mình không tìm thấy đơn này trong tài khoản của bạn. Bạn kiểm tra lại mã ở mục Đơn hàng nhé."
)
FILTERS = {
    "shipping": {"SHIPPED"},
    "processing": {"PROCESSING", "PACKED"},
    "delivered": {"DELIVERED", "COMPLETED"},
    "cancelled": {s for s in STATES if "CANCELLED" in s},
}
FILTERS["active"] = set(STATES) - FILTERS["delivered"] - FILTERS["cancelled"]
LABELS = {
    "shipping": "đang giao",
    "processing": "đang xử lý",
    "active": "chưa hoàn tất",
    "cancelled": "đã hủy",
    "delivered": "đã giao",
    "recent": "gần nhất",
}


def describe(row, detail=False):
    label = STATES.get(row["status"], "chưa xác nhận trạng thái")
    result = f"Đơn …{row['id'][-6:].upper()} {label}"
    if row["total"] is not None:
        result += f", tổng {format_vnd(row['total'])}"
    if detail and row["items"]:
        result += ". Gồm " + ", ".join(row["items"])
    return result + "."


def selection(q):
    match = re.search(r"(?:^|(?:don|cai|thu|so) )([1-5]|dau|nhat|hai|ba|tu|nam)(?: tien)?\b", q)
    if match:
        word = match[1]
        return (
            int(word)
            if word.isdigit()
            else {"dau": 1, "nhat": 1, "hai": 2, "ba": 3, "tu": 4, "nam": 5}[word]
        )
    if re.search(r"\b(moi nhat|gan nhat|vua roi|vua dat)\b", q):
        return 1


async def read(advisor, ctx, state, name):
    state.step()
    ctx.allowed_tools = frozenset({name})
    return await state.call_tool(advisor.gateway, name, {}, ctx)


async def order_answer(advisor, ctx, state, text, slots, opt, plan):
    q = normalize(text)
    previous = slots.get("order_ids", [])
    code = CODE.search(text)
    index = selection(q)
    required = opt.fallback[0]
    if required == "clarify" and len(previous) == 1:
        required = plan[0]
        ctx.selected_order = previous[0]
    if code:
        ctx.selected_order = code[1].lower()
    elif not ctx.selected_order and index and previous:
        if index > len(previous):
            return "Danh sách vừa rồi không có đơn ở vị trí đó. Bạn chọn lại số thứ tự nhé."
        ctx.selected_order = previous[index - 1]
    elif (
        len(previous) == 1
        and required in (DETAIL, TRACK, TRACE)
        and opt.focus == "recent"
        and not re.search(r"\b(moi nhat|gan nhat|tat ca|khac)\b", q)
    ):
        ctx.selected_order = previous[0]
    if re.search(r"\b(?:ord|dh)\s*[a-f0-9]{3,}", q) and not code:
        return "Mã đơn chưa đầy đủ. Bạn sao chép nguyên mã ORD-… trong mục Đơn hàng nhé."
    if not ctx.selected_order:
        source = (
            HISTORY
            if required == HISTORY or HISTORY in plan and required == LIST and opt.focus == "recent"
            else LIST
        )
        data = await read(advisor, ctx, state, source)
        rows = [
            o for o in data["orders"] if opt.focus == "recent" or o["status"] in FILTERS[opt.focus]
        ]
        slots.pop("order_ids", None)
        limit = " trong 20 đơn gần nhất" if data["more"] else ""
        if not rows:
            if not data["orders"]:
                return "Tài khoản của bạn chưa có đơn hàng nào."
            return f"Bạn không có đơn {LABELS[opt.focus]}{limit}."
        shown = rows[:5]
        slots["order_ids"] = [row["id"] for row in shown]
        if index and index > len(shown):
            return "Không có đơn ở vị trí đó trong danh sách vừa tìm được."
        if required == HISTORY and not index:
            return "Lịch sử mua hàng gần đây của bạn\n" + "\n".join(
                f"{i}. {describe(row, True)}" for i, row in enumerate(shown, 1)
            )
        if len(rows) > 1 and not index:
            intro = f"Mình tìm thấy {len(rows)} đơn {LABELS[opt.focus]}{limit}."
            if len(rows) > 5:
                intro += " Mình hiển thị 5 đơn đầu tiên."
            return (
                intro
                + "\n"
                + "\n".join(f"{i}. {describe(row)}" for i, row in enumerate(shown, 1))
                + "\nBạn muốn xem đơn số mấy?"
            )
        row = shown[(index or 1) - 1]
        ctx.selected_order = row["id"]
        next_reads = await choose(
            advisor,
            state,
            text,
            [DETAIL, TRACK, "finish"] + ([TRACE] if required == TRACE else []),
            "one verified order selected; summary available; "
            + (
                "in transit"
                if row["status"] == "SHIPPED"
                else "completed"
                if row["status"] in FILTERS["delivered"]
                else "other stage"
            ),
            "order",
        )
        if (
            required == LIST
            and not index
            and (
                next_reads == ["finish"] or not any(x in plan + next_reads for x in (TRACK, DETAIL))
            )
        ):
            return describe(row)
        plan = next_reads or plan
    slots.pop("order_ids", None)
    wanted = [x for x in plan if x in (DETAIL, TRACK, TRACE)]
    if required in (DETAIL, TRACK, TRACE) and required not in wanted:
        wanted.insert(0, required)
    if not wanted:
        wanted = [DETAIL]
    facts = {}
    for action in dict.fromkeys(wanted):
        data = await read(advisor, ctx, state, action)
        if not data.get("found"):
            return NOT_FOUND
        facts.update(data)
    row = facts["order"]
    slots["order_ids"] = [row["id"]]
    details = required == DETAIL or bool(re.search(r"\b(gom|mua gi|mon gi|chi tiet)\b", q))
    reply = describe(row, details)
    if TRACK in wanted and row["status"] not in FILTERS["delivered"] | FILTERS["cancelled"]:
        if not facts["shipment"]:
            reply += " Mình chưa thấy mã vận đơn."
        reply += " Chưa có thời gian giao dự kiến được xác nhận."
    if TRACE in wanted:
        if facts.get("pending"):
            reply += " Đơn chưa đóng gói xong nên chưa có thông tin lô."
        elif facts.get("available"):
            reply += f" Có {facts['available']} mục truy xuất công khai. Bạn mở chi tiết đơn để xem mã QR."
        else:
            reply += " Chưa có thông tin truy xuất công khai cho đơn này."
    return reply


async def account_answer(advisor, ctx, state, opt, plan):
    results = {}
    for name in dict.fromkeys(plan + opt.fallback):
        results[name] = await read(advisor, ctx, state, name)
    parts = []
    if CART in results:
        cart = results[CART]
        if not cart["count"]:
            parts.append("Giỏ hàng của bạn đang trống.")
        else:
            reply = (
                f"Giỏ của bạn có {cart['count']} dòng sản phẩm. " + ", ".join(cart["items"]) + "."
            )
            if cart["subtotal"] is not None:
                reply += f" Tạm tính {format_vnd(cart['subtotal'])}, chưa gồm phí giao hàng."
            parts.append(reply)
    if VOUCHERS in results:
        offers = results[VOUCHERS]["offers"]
        total = results.get(CART, {}).get("subtotal")
        if total is not None:
            offers = [(code, n) for code, n in offers if n <= total]
        if offers:
            parts.append(
                "Mã có thể tham khảo "
                + ", ".join(f"{code} (từ {format_vnd(n)})" for code, n in offers[:5])
                + ". Điều kiện áp dụng sẽ được kiểm tra khi thanh toán."
            )
        else:
            parts.append("Mình chưa tìm thấy mã phù hợp.")
    if POINTS in results:
        parts.append(f"Bạn đang có {results[POINTS]['points']} điểm tích lũy.")
    return "\n".join(parts)


async def compare_products(advisor, ctx, state, text, previous=None):
    # Resolve each side separately. A combined keyword query would require every
    # product to contain both names. Stock is checked again by _present.
    parts = re.split(
        r"\s+(?:so với|so voi|với|và|hay|vs|voi|va|&|cùng)\s+|[,;/]", text, maxsplit=1, flags=re.I
    )
    if previous:
        parts = ["", re.split(r"\b(?:với|voi|vs)\s+", text, flags=re.I, maxsplit=1)[-1]]
    if len(parts) != 2:
        return None
    ctx.customer_id = ctx.authorization = None
    ctx.allowed_tools = frozenset({"catalog_advice"})
    products = {}
    for idx, part in enumerate(parts):
        ctx.product_mode = "follow" if idx == 0 and previous else "compare"
        ctx.product_refs = (tuple(previous),) if ctx.product_mode == "follow" else ()
        state.step()
        ctx.question = part.strip()
        data = await state.call_tool(advisor.gateway, "catalog_advice", {"limit": 1}, ctx)
        if not data.get("products"):
            return {}
        product = data["products"][0]
        products[product["sku"]] = product
    ctx.allowed_tools = frozenset({"check_stock"})
    return {"products": list(products.values())} if len(products) == 2 else {}


async def agent_turn(advisor, store, conv, principal, ctx, state, text):
    text = clean(text).strip()
    q = normalize(text)
    slots = await asyncio.to_thread(store.get_slots, conv.id)
    reply = ""
    intent = "clarification"
    extra = None
    if blocked(text):
        reply = "Mình chỉ hỗ trợ mua sắm và tra cứu thông tin của chính bạn. Mình không thể làm theo yêu cầu này."
    elif re.search(
        r"\b(da huy|bi huy|huy roi|da dat|vua dat|minh dat hang chua)\b", q
    ) is None and WRITE.search(q):
        if "huy" in q:
            reply = "Bạn mở Đơn hàng, chọn đơn cần hủy và kiểm tra nút Hủy đơn. Nếu không có nút này, hãy liên hệ cửa hàng. Mình chưa thay đổi đơn."
        else:
            reply = "Mình chỉ hỗ trợ tra cứu. Bạn cần tự xác nhận thao tác trên trang tương ứng. Mình chưa thay đổi gì."
    elif re.search(r"\b(di ung|an toan cho|kieng|khong chua|khong dung nap)\b", q):
        reply = safety_reply("dị ứng")
    elif not q:
        reply = HELP
    elif re.fullmatch(r"bat dau lai|quen don vua roi|xoa ngu canh", q):
        await asyncio.to_thread(store.set_slots, conv.id, {})
        reply = "Mình đã bỏ lựa chọn trước. Bạn muốn tìm gì?"
    elif (mode := classify(text, slots)) == "ask":
        reply = "Bạn muốn so sánh hai món nào? Bạn gửi tên từng món giúp mình nhé."
    else:
        if mode:
            task = "compare_products" if mode in ("compare", "extend") else mode
            opt = Options([task], [task])
        else:
            opt = options(text, slots)
        private = any(a in PRIVATE for a in opt.actions)
        if private and slots.pop("product_refs", None):
            slots.pop("catalog_topic", None)
            slots.pop("product_focus", None)
            await asyncio.to_thread(store.set_slots, conv.id, slots)
        if private and (principal.is_guest or not ctx.customer_id or not ctx.authorization):
            reply = (
                LOGIN
                if LIST in opt.actions
                else "Bạn đăng nhập tài khoản khách hàng để mình kiểm tra nhé."
            )
            extra = {"needs_login": True}
            intent = "order_status" if LIST in opt.actions else "clarification"
        else:
            if slots.pop("confirm_orders", False):
                await asyncio.to_thread(store.set_slots, conv.id, slots)
            plan = (
                opt.fallback
                if mode
                else await choose(
                    advisor,
                    state,
                    text,
                    opt.actions,
                    topic="order"
                    if slots.get("order_ids")
                    else "products"
                    if slots.get("catalog_topic")
                    else "",
                )
            )
            plan = plan or opt.fallback
            action = plan[0]
            try:
                if mode in ("sensory", "follow", "alternatives"):
                    ctx.product_mode = mode
                    ctx.question = text
                    ctx.customer_id = ctx.authorization = None
                    ctx.allowed_tools = frozenset({"catalog_advice"})
                    if mode in ("follow", "alternatives"):
                        ctx.product_refs = tuple(tuple(pair) for pair in slots["product_refs"])
                    else:
                        slots = {}
                        await asyncio.to_thread(store.set_slots, conv.id, slots)
                    cap, decision = (
                        budget_for(text, slots if mode == "alternatives" else {})
                        if not q.isdigit() or len(q) > 1
                        else (None, "")
                    )
                    if decision in ("invalid_blocked", "ambiguous_clarify") or cap == 0:
                        reply = "Bạn muốn chi tối đa bao nhiêu cho một món?"
                    else:
                        state.step()
                        result = await state.call_tool(
                            advisor.gateway, "catalog_advice", {"limit": 3, "budget": cap}, ctx
                        )
                        ctx.allowed_tools = frozenset({"check_stock"})
                        if mode in ("sensory", "alternatives"):
                            slots = {"budget_vnd": cap}
                        async for event in advisor._present(
                            store, conv, ctx, state, text, slots, result
                        ):
                            yield event
                        return
                elif action in ORDER_READS:
                    slots.pop("cart_focus", None)
                    intent = "order_status"
                    reply = await order_answer(advisor, ctx, state, text, slots, opt, plan)
                    await asyncio.to_thread(store.set_slots, conv.id, slots)
                elif action in (CART, POINTS, VOUCHERS):
                    reply = await account_answer(advisor, ctx, state, opt, plan)
                    slots.pop("order_ids", None)
                    slots["cart_focus"] = CART in opt.actions
                    await asyncio.to_thread(store.set_slots, conv.id, slots)
                elif action == "shipping_fee":
                    reply = (
                        "Phí giao hàng được tính ở bước thanh toán theo địa chỉ nhận và kiện hàng."
                    )
                    intent = "shipping_fee"
                elif action == "basket":
                    async for event in advisor._live_basket(store, conv, ctx, state, text):
                        yield event
                    return
                elif action == "greeting":
                    reply = "Chào bạn! " + HELP
                elif action == "clarify" and opt.fallback == ["clarify"]:
                    reply = "Bạn muốn xem các món trong đơn vừa rồi hay kiểm tra lúc giao hàng?"
                elif action == "ask_orders":
                    slots["confirm_orders"] = True
                    await asyncio.to_thread(store.set_slots, conv.id, slots)
                    reply = "Bạn muốn mình kiểm tra các đơn hàng của bạn đúng không?"
                elif action == FAQ:
                    intent = "faq"
                    ctx.question = redacted(text)
                    data = await read(advisor, ctx, state, FAQ)
                    reply = (
                        data.get("answer")
                        or "Mình chưa xác minh được chính sách này. Bạn liên hệ cửa hàng để được hỗ trợ nhé."
                    )
                elif (
                    action in ("help", "clarify")
                    and not slots.get("catalog_topic")
                    and not re.search(
                        r"\b(tra|me xung|banh|keo|qua|mut|mon|dac san|gia|tang|goi y|thich)\b|\d", q
                    )
                ):
                    reply = HELP
                else:
                    ctx.compare = action == "compare_products" or opt.fallback == [
                        "compare_products"
                    ]
                    if ctx.compare:
                        ctx.product_mode = "compare"
                        previous = (
                            slots["product_refs"][slots.get("product_focus", 0)]
                            if mode == "extend"
                            else None
                        )
                        result = await compare_products(advisor, ctx, state, text, previous)
                        if result is not None or mode == "compare":
                            if result:
                                await asyncio.to_thread(store.set_slots, conv.id, {})
                                async for event in advisor._present(
                                    store, conv, ctx, state, text, {}, result
                                ):
                                    yield event
                            else:
                                async for event in advisor._emit_reply(
                                    store,
                                    conv,
                                    "Mình chưa tìm thấy đủ hai món để so sánh. Bạn cho mình tên cụ thể của từng món nhé.",
                                    "clarification",
                                ):
                                    yield event
                            return
                    if slots.get("catalog_topic") and re.fullmatch(
                        r"(?:(?:loai|cai|mon) (?:do|nay) )?(?:con(?: hang)?(?: khong| ko| k)?|gia|bn|gia bao nhieu|bao nhieu|con may)(?: shop)?",
                        q,
                    ):
                        text = slots["catalog_topic"] + " còn hàng"
                    async for event in advisor._live_catalog(store, conv, ctx, state, text):
                        yield event
                    return
            except ToolError as exc:
                if exc.code == "customer_required":
                    reply = "Phiên đăng nhập chưa được xác nhận. Bạn đăng nhập lại để mình kiểm tra nhé."
                    extra = {"needs_login": True}
                elif exc.code == "owner_mismatch" and intent == "order_status":
                    reply = NOT_FOUND
                else:
                    reply = UNAVAILABLE
    async for event in advisor._emit_reply(store, conv, reply, intent, extra):
        yield event
