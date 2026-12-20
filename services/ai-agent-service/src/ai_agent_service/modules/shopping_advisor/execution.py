"""Execute bounded public reads and resolve alternatives within the same stock snapshot."""

from __future__ import annotations

import re

from ...platform.gateway import ToolError
from ...platform.runtime import BudgetExceeded
from .needs import ASK_FOOD, Needs
from .planner import READS, propose, select_reads


def safety_reply(text: str) -> str:
    if re.search(r"dị ứng|an toàn cho|kiêng|không chứa|không dung nạp", text):
        return (
            "Mình chưa xác minh được thành phần và nguy cơ nhiễm chéo. "
            "Bạn hãy kiểm tra nhãn và hỏi nhà sản xuất trước khi chọn nhé."
        )
    if re.search(r"đặt (?:đơn|hàng)|thêm .*giỏ|thanh toán hộ|hủy đơn|huỷ đơn", text):
        return (
            "Mình chỉ có thể tư vấn và tra cứu. Bạn cần tự thao tác trong giỏ hàng "
            "hoặc trang đơn hàng. Mình chưa thay đổi gì."
        )
    if re.search(r"ưu đãi|khuyến m[ãạ]i|miễn phí|giảm giá|voucher|coupon", text):
        return (
            "Mình chưa xác minh được ưu đãi cho đơn này. "
            "Bạn kiểm tra giá cuối cùng và mã áp dụng khi thanh toán nhé."
        )
    if re.search(r"hạn (?:sử dụng|dùng)|bảo quản|để được bao lâu|chứng nhận", text):
        return (
            "Mình chưa xác minh được thông tin này. Bạn kiểm tra trên bao bì hoặc hỏi cửa hàng nhé."
        )
    if "không phải đồ ăn" in text:
        return "Mình chưa tìm được món theo yêu cầu trong danh mục đặc sản. Bạn muốn xem nhóm nào khác?"
    return ""


def can_afford(needs: Needs, products: dict) -> bool:
    """Cheap pre-check only. The final allocation always runs after eligibility."""
    from .bundles import bundle

    candidates = list(products.values())
    _, cards = bundle(needs, [candidates] * len(needs.people))
    return bool(cards)


async def execute_reads(advisor, ctx, state, question: str, needs: Needs):
    state.step()
    plan = await propose(advisor.llm, advisor.settings, state, question, needs)
    if (
        plan
        and plan.goal == "clarify"
        and not needs.multi
        and not needs.boxes
        and not needs.catalog_topic
        and not needs.people[0].family
    ):
        return {"question": ASK_FOOD}
    reads = select_reads(needs, plan)
    # An authenticated session gives the planner no extra capabilities.
    ctx.authorization = None
    ctx.customer_id = None
    ctx.allowed_tools = frozenset(READS)
    unique = {read.model_dump_json(): read for read in reads}
    remaining = state.max_tool_calls - state.tool_calls - len(unique)
    if remaining < len(unique):
        raise BudgetExceeded("insufficient stock checks for shopping plan")
    limit = min(4, remaining // len(unique))
    groups = {}
    products = {}
    retried = False
    for index, (key, read) in enumerate(unique.items()):
        state.step()
        ctx.question = question if not needs.multi else (read.family or read.taste or "hộp quà")
        args = {
            "family": read.family,
            "taste": read.taste,
            "limit": limit,
            "topic": needs.catalog_topic,
            "budget": None if needs.multi else needs.budget_vnd,
        }
        try:
            result = await state.call_tool(advisor.gateway, read.tool, args, ctx)
        except ToolError as exc:
            # One repeat of a transient public GET per turn. Reserve the
            # remaining searches, stock checks and final validation steps.
            reads_left = len(unique) - index
            available = state.max_tool_calls - state.tool_calls - len(products) - reads_left
            if (
                retried
                or exc.code not in {"tool_timeout", "upstream_unavailable"}
                or available < reads_left
                or state.steps + reads_left + 1 + int(needs.multi) > state.max_steps
            ):
                raise
            retried = True
            state.step()
            limit = min(limit, available // reads_left)
            result = await state.call_tool(
                advisor.gateway, read.tool, {**args, "limit": limit}, ctx
            )
        if result["action"] == "clarify":
            return {"question": ASK_FOOD}
        if not needs.multi:
            needs.catalog_topic = result["topic"]
        groups[key] = []
        for item in result["products"]:
            sku = item["sku"]
            if sku in products and item != products[sku]:
                raise BudgetExceeded("inconsistent SKU snapshot")
            products[sku] = item
            groups[key].append(sku)
    # If generic gifts exceed the limit, try loose specialties without relaxing
    # explicit box, flavour or family requirements. Reserve one stock check per SKU.
    if (
        needs.multi
        and not needs.boxes
        and len(unique) == 1
        and not any(p.family or p.taste for p in needs.people)
    ):
        group = next(iter(groups.values()))
        capacity = state.max_tool_calls - state.tool_calls - len(products) - 1
        if capacity > 0 and not can_afford(needs, products):
            state.step()
            result = await state.call_tool(
                advisor.gateway, "match_preferences", {"limit": min(4, capacity)}, ctx
            )
            for item in result["products"]:
                if item["sku"] not in products:
                    products[item["sku"]] = item
                    group.append(item["sku"])
    ctx.allowed_tools = frozenset({"check_stock"})
    state.step()
    return {
        "products": list(products.values()),
        "groups": [groups[r.model_dump_json()] for r in reads],
    }
