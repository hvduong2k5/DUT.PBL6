"""Allocate one verified unit per recipient, without changing the cart."""

from __future__ import annotations

from collections import Counter
from itertools import product

from .needs import Needs


def format_vnd(amount: int) -> str:
    return f"{amount:,}".replace(",", ".") + "đ"


def bundle(needs: Needs, groups: list[list[dict]]) -> tuple[str, list[dict]]:
    # At most four people. Check quantities across
    # the whole order, including different preferences pointing to one SKU.
    cap = needs.budget_vnd
    assert cap and len(groups) == len(needs.people)
    total_cap = cap * len(groups) if needs.scope == "each" else cap
    best = None
    closest = None
    for choice in product(*groups):
        units = Counter(p["sku"] for p in choice)
        if needs.variety == "different" and len(units) != len(groups):
            continue
        if needs.variety == "same" and len(units) != 1:
            continue
        if any(units[p["sku"]] > p["stock"] for p in choice):
            continue
        prices = [p["price_vnd"] for p in choice]
        total = sum(prices)
        required = max(prices) if needs.scope == "each" else total
        if required > cap:
            closest = min(closest or required, required)
            continue
        if not best or total < best[0]:
            best = (total, choice)
    if not best:
        if closest:
            scope = "mỗi người" if needs.scope == "each" else "tổng cộng"
            question = (
                "Bạn muốn chọn các phần giống nhau hay tăng ngân sách?"
                if needs.variety == "different"
                else "Bạn muốn đổi món hay tăng ngân sách?"
            )
            return (
                f"Trong các lựa chọn mình kiểm tra, cần ít nhất {format_vnd(closest)} "
                f"{scope}, vượt {format_vnd(closest - cap)}. {question}"
            ), []
        return (
            "Mình chưa xác nhận đủ hàng cho tất cả các phần theo yêu cầu. Bạn muốn đổi loại quà nào?",
            [],
        )
    total, choice = best
    lines = []
    for i, (person, item) in enumerate(zip(needs.people, choice, strict=True), start=1):
        label = (
            person.label.capitalize()
            if person.label and "người" not in person.label
            else f"Người {i}"
        )
        lines.append(f"{label} nhận {item['name']} ({format_vnd(item['price_vnd'])}).")
    if needs.scope == "each":
        lines.append(f"Mỗi phần trong mức {format_vnd(cap)}.")
    lines.append(
        f"Tổng tiền hàng {format_vnd(total)}, còn dư {format_vnd(total_cap - total)} "
        "trước phí giao hàng và ưu đãi."
    )
    return "\n".join(lines), list({p["sku"]: p for p in choice}.values())
