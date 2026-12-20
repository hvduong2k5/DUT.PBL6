"""Select public storefront items using only the current catalog and verified budget."""

from __future__ import annotations

import re
import unicodedata

from ...platform.budget_evidence import ABSENT, parse_budget_evidence, resolve_budget


def normalize(text: str) -> str:
    folded = unicodedata.normalize("NFD", text.lower().replace("đ", "d"))
    words = re.findall(r"[a-z0-9]+", "".join(c for c in folded if not unicodedata.combining(c)))
    return re.sub(r"(\d)(g|kg|ml|cai)\b", r"\1 \2", " ".join(words))


def budget_for(text: str, slots: dict) -> tuple[int | None, str]:
    """Do not reinterpret quoted prices, weights or suggested amounts as a budget."""
    statement = text.strip()
    if re.fullmatch(r"\d[\d.,]*\s*(?:k|nghìn|ngàn|triệu|đ|vnd|₫)?[.!]?", statement, re.I):
        statement = "ngân sách " + statement
    statement = re.sub(
        r"\b(duoi|tam|toi da|ngan sach)\s+(?=\d)",
        lambda m: (
            {"duoi": "dưới", "tam": "tầm", "toi da": "tối đa", "ngan sach": "ngân sách"}[
                m[1].lower()
            ]
            + " "
        ),
        statement,
        flags=re.I,
    )
    # A trailing amount after a direct shopping request can only narrow results.
    # Ignore price assertions, negations, weights and standalone model claims.
    tail = re.fullmatch(
        r"([\w\s]+?)\s+(\d[\d.,]*\s*(?:k|nghìn|ngàn|triệu|đ|vnd|₫))[.!?]?", statement, re.I
    )
    if (
        tail
        and re.search(r"\b(mua|quà|tặng|tìm|chọn|gợi ý)\b", tail[1], re.I)
        and not re.search(r"\b(giá|là|không|đừng|bỏ|sai|nhầm)\b|\d", tail[1], re.I)
    ):
        statement = "ngân sách " + tail[2]
    evidence = parse_budget_evidence([statement])
    budget, decision = resolve_budget(evidence, None, [statement])
    if evidence.status == ABSENT and not re.search(r"bỏ ngân sách|không giới hạn", text, re.I):
        budget = slots.get("budget_vnd")
    if budget and decision == "evidence" and "duoi" in normalize(text):
        budget -= 1
    if budget and "re hon" in normalize(text) and slots.get("last_price"):
        budget = min(budget, slots["last_price"] - 1)
    elif "re hon" in normalize(text) and slots.get("last_price"):
        budget = slots["last_price"] - 1
    return budget, decision


def rank_catalog(items: list[dict], text: str, previous: str, budget: int | None):
    """Match the full name before category terms. Retain only catalog-derived topics."""
    query = normalize(text)
    names = [normalize(item["name"]) for item in items]
    tokens = set(query.split())
    exact = [name for name in names if f" {name} " in f" {query} "]
    # Short gift and weight terms matter only in a phrase, not as standalone names.
    skip = {
        "g",
        "kg",
        "ml",
        "cai",
        "goi",
        "hop",
        "bo",
        "bon",
        "hue",
        "do",
        "non",
        "la",
        "in",
        "co",
        "hai",
        "lop",
        "hu",
        "den",
        "tim",
        "mat",
        "qua",
        "nguyen",
    }
    vocabulary = {word for name in names for word in name.split() if not word.isdigit()} - skip
    wanted = tokens & vocabulary
    # Match flavour notes against a word in the original accented description.
    flavour = next(
        (word for word in ("ít ngọt", "cay", "chua", "đắng", "mặn", "bùi") if word in text.lower()),
        None,
    )
    if flavour == "cay":
        wanted.discard("cay")
    if "không quá" in text.lower() and "quà" not in text.lower():
        gift_words = tokens - {"qua"}
    else:
        gift_words = tokens
    if "mẹ" in text.lower() and "xung" not in tokens:
        wanted.discard("me")
    gift = bool(gift_words & {"qua", "bieu", "tang", "tet", "combo", "set"})
    # Avoid treating conversational words like "mình muốn tìm trà" as product attributes.
    if "trà tim sen" in text.lower() or "tra tim sen" in query:
        wanted.add("tim")
    if "la sen" in query:
        wanted.add("la")
    if "me den" in query:
        wanted.add("den")
    if "banh in" in query:
        wanted.add("in")
    size = re.search(r"\b(\d+) (g|kg|ml|cai)\b", query)
    if exact:
        topic = max(exact, key=len)
    elif wanted:
        topic = " ".join(sorted(wanted))
    elif gift:
        topic = "qua"
    elif (
        previous
        and "tat ca" not in query
        and (budget or size or re.search(r"loai|mon khac|them|re hon|dat nhat", query))
    ):
        topic = previous
    else:
        topic = ""
    if previous and topic == previous and "re hon" in query:
        # Broaden a specific product to its family for a cheaper alternative.
        if previous in names:
            topic = previous.split()[0]
            if previous.startswith("me xung"):
                topic = "me xung"
            elif previous.startswith("hop qua"):
                topic = "qua"
    if (
        not topic
        and not budget
        and not flavour
        and not re.search(r"goi y|dac san|ban gi|tu van|mon nao", query)
    ):
        return [], "", "clarify"

    ranked = []
    strict_taste = flavour and flavour != "ít ngọt"
    for_gift = topic == "qua" and "hop" in tokens
    for item, name in zip(items, names):
        if exact and name != topic:
            continue
        if size and f" {size[0]} " not in f" {name} ":
            continue
        words = set(name.split())
        if topic == "qua":
            if "qua" not in words and (for_gift or "bo" not in words):
                continue
        elif not set(topic.split()).issubset(words):
            continue
        price = (item.get("base_price") or {}).get("units")
        if not isinstance(price, int) or price <= 0 or (budget is not None and price > budget):
            continue
        if item.get("stock_available") == 0:
            continue
        # A tea request should not prefer a snack containing tea.
        primary = name.split()[0] in tokens or name.split()[0] in topic.split()
        note = (item.get("summary") or "").lower()
        taste_match = bool(flavour and flavour in note)
        if strict_taste and not taste_match:
            continue
        if "tra" in topic.split() and "tra" in words and not name.startswith("tra ") and not exact:
            continue
        descending = "dat nhat" in query or "cao nhat" in query
        ranked.append((not taste_match, not primary, -price if descending else price, name, item))
    ranked.sort(key=lambda row: row[:-1])
    take = 1 if "re nhat" in query or "dat nhat" in query else 4
    if flavour == "ít ngọt" and ranked and not ranked[0][0]:
        ranked = [row for row in ranked if not row[0]]
    return [row[-1] for row in ranked[:take]], topic, "search"
