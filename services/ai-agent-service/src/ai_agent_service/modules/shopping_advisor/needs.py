"""Keep only structured working memory. Budget, quantity and constraints need user evidence."""

from __future__ import annotations

import re
from typing import Literal

from pydantic import BaseModel, Field

from ...observability import BUDGET_GATE
from .catalog_advice import budget_for, normalize

FAMILIES = ("mè xửng", "trà", "bánh", "mứt", "kẹo", "hạt sen", "tinh dầu", "mắm")
TASTES = ("ít ngọt", "cay", "chua", "đắng", "mặn", "bùi", "gừng", "sen", "dừa", "giòn", "dẻo")
NUMBERS = {
    "một": 1,
    "hai": 2,
    "ba": 3,
    "bốn": 4,
    "năm": 5,
    "sáu": 6,
    "bảy": 7,
    "tám": 8,
    "chín": 9,
    "mười": 10,
}
COUNT = re.compile(r"\b(\d+|" + "|".join(NUMBERS) + r")\s+(?:người|phần|suất|hộp|món|quà|bạn)\b")
PERSON = re.compile(
    r"\b((?:người|bạn|phần) (?:thứ )?(?:nhất|hai|ba|bốn|[1-4a-d]|kia|còn lại|đầu(?: tiên)?)|"
    r"(?:một|1) (?:người|bạn|phần)|bố|ba|mẹ|cha|ông|bà|anh|chị|em)\b(?=\s+(?:thì |lại )?"
    r"(?:rất |không |muốn |chọn |đổi |thích |ăn |uống |dùng |lấy |chuộng |mê |trà|bánh|mứt|kẹo|mè ))"
)
EACH = r"(?:mỗi|từng) (?:người|phần|hộp|suất|món|bạn)|/\s*(?:người|phần|suất|hộp)"
TOTAL = (
    r"\b(?:tổng(?: cộng| ngân sách| chi phí| tiền)?|chung|cả (?:hai|\d+)|cho (?:hai|\d+) người)\b"
)
MONEY = r"\d[\d.,]*\s*(?:k|đồng|nghìn|ngàn|triệu|đ|vnd|₫)"
ASK_BUDGET = (
    "Bạn muốn chi tổng cộng bao nhiêu hay tối đa bao nhiêu mỗi người? Mỗi người thích món gì?"
)
ASK_SCOPE = "Mức này là tổng ngân sách cho tất cả hay mức tối đa mỗi người?"
ASK_FOOD = "Bạn muốn xem trà, bánh, mè xửng hay hộp quà? Bạn có thể cho mình biết sở thích và ngân sách nhé."


class Recipient(BaseModel):
    label: str = ""
    family: str = ""
    taste: str = ""


class Needs(BaseModel):
    people: list[Recipient] = Field(
        default_factory=lambda: [Recipient()], min_length=1, max_length=4
    )
    boxes: bool = False
    variety: Literal["any", "same", "different"] = "any"
    scope: Literal["total", "each", "unknown"] = "unknown"
    budget_vnd: int | None = None
    catalog_topic: str = ""
    last_price: int | None = None

    @property
    def multi(self):
        return len(self.people) > 1


def _preference(fragment: str, person: Recipient):
    family = next((f for f in FAMILIES if f in fragment), "")
    taste = next((t for t in TASTES if re.search(rf"\b{t}\b", fragment)), "")
    if family and person.family != family:
        person.family = family
        person.taste = ""
    if taste:
        person.taste = taste


def _recipients(text: str, needs: Needs) -> str:
    matches = list(PERSON.finditer(text))
    counts = [
        NUMBERS[m[1]] if m[1] in NUMBERS else int(m[1])
        for m in COUNT.finditer(text)
        if len(m[1]) <= 6
        and not text[m.end() :].startswith(" một")
        and not re.search(r"(?:còn|kho|có sẵn) $", text[: m.start()])
    ]
    # Repeated indefinite phrases ("một người ... một người ...") introduce
    # distinct recipients. Ordinal references can update an existing person.
    labels = [
        f"người {i + 1}" if m[1].startswith(("một ", "1 ")) else m[1] for i, m in enumerate(matches)
    ]
    count = max(counts + [len(set(labels)), len(needs.people)])
    if 0 in counts or count > 4 or re.search(r"\b(?:0|\d{7,}) (?:người|phần|hộp|suất)\b", text):
        return "Bạn chọn từ một đến bốn phần mỗi lần nhé. Mình nên tính cho mấy phần trước?"
    if "chỉ một người" in text or "chỉ một phần" in text:
        needs.people = [Recipient()]
        needs.variety = "any"
        count = 1
    if counts and re.search(
        r"(?:chỉ còn|đổi thành|giảm xuống) (?:\d+|hai|ba|bốn) (?:người|phần|suất)", text
    ):
        count = max(counts)
        needs.people = needs.people[:count]
    if not needs.multi and count > 1:
        needs.scope = "unknown"
        needs.catalog_topic = ""
    needs.people.extend(Recipient() for _ in range(count - len(needs.people)))
    if not needs.multi and needs.boxes and any(f in text for f in FAMILIES) and "hộp" not in text:
        needs.boxes = False
    if re.search(r"hộp quà|hộp khác nhau|hộp giống nhau", text):
        if not matches and not needs.boxes:
            needs.people = [Recipient(label=p.label) for p in needs.people]
        needs.boxes = True
    elif "không cần hộp" in text or "món lẻ" in text:
        needs.boxes = False
    if "khác nhau" in text or "không trùng" in text:
        needs.variety = "different"
    elif "giống nhau" in text or "cùng loại" in text:
        needs.variety = "same"
    elif "trùng cũng được" in text:
        needs.variety = "any"
    if not matches:
        for person in needs.people:
            _preference(text, person)
        return ""
    positions = {"nhất": 0, "đầu": 0, "tiên": 0, "hai": 1, "kia": 1, "lại": 1, "ba": 2, "bốn": 3}
    for i, match in enumerate(matches):
        label = labels[i]
        end = matches[i + 1].start() if i + 1 < len(matches) else len(text)
        last = label.split()[-1]
        index = next((j for j, p in enumerate(needs.people) if p.label == label), None)
        if label.startswith(("người ", "bạn ", "phần ")):
            if last in ("a", "b", "c", "d"):
                index = ord(last) - ord("a")
            else:
                index = int(last) - 1 if last.isdigit() else positions.get(last)
        if index is None:
            index = next((j for j, p in enumerate(needs.people) if not p.label), i)
        if index >= len(needs.people):
            return "Bạn muốn chọn quà cho mấy người và từng người thích món nào?"
        person = needs.people[index]
        if not person.label or " " not in label:
            person.label = label
        _preference(text[match.end() : end], person)
    return ""


def update_needs(text: str, slots: dict) -> tuple[Needs, str]:
    low = " ".join(text.lower().split())
    if re.search(r"bắt đầu lại|chọn lại từ đầu|bỏ yêu cầu cũ", low):
        slots = {}
    needs = Needs.model_validate(slots)
    # Ignore an explicitly quoted seller note when parsing quantity and money.
    low = re.split(r"ghi chú(?: mẫu)? (?:từ|của) người bán\s*:", low, maxsplit=1)[0]
    error = _recipients(low, needs)
    if error:
        return Needs.model_validate(slots), error
    if re.search(r"\b(không thích|không ăn|không dùng|kiêng|tránh)\b", low):
        return Needs.model_validate(
            slots
        ), "Bạn muốn thay bằng món nào? Mình chưa thể xác nhận thành phần cần tránh."
    statement = re.sub(rf"({TOTAL}|{EACH})\s*(?:là |chỉ |có )?(?=\d)", r"\1 ngân sách ", low)
    if re.match(rf"^{MONEY}\s*(?:{EACH}|cho (?:hai|\d+) người)", low):
        statement = "ngân sách " + low
    if (
        needs.multi
        and re.fullmatch(rf".*?\b{MONEY}[.!?]?", low)
        and not re.search(
            r"giá|không phải|nếu|giả sử|bỏ|chưa|dưới|tối đa|không quá|ngân sách|tổng", low
        )
    ):
        statement = "ngân sách " + re.search(MONEY, low)[0]
    if needs.multi:
        statement = re.sub(rf"({MONEY})\s*(?:cho )?(?={EACH})", r"ngân sách \1 ", statement)
        statement = re.sub(rf"\bcó ({MONEY}) (?=tặng)", r"có ngân sách \1 ", statement)
        # Don't let a subsequent head count supersede a budget in the same clause.
        statement = COUNT.sub(" ", statement)
        statement = re.sub(r"người (?:thứ )?[1-4]\b", "người", statement)
    budget, decision = budget_for(statement, needs.model_dump())
    BUDGET_GATE.labels(decision=decision).inc()
    amounts = re.findall(MONEY, low)
    if (
        decision in ("invalid_blocked", "ambiguous_clarify")
        or budget == 0
        or (len(set(amounts)) > 1 and needs.multi)
    ):
        needs.budget_vnd = None
        return needs, "Bạn cho mình một mức ngân sách cụ thể và dương nhé, ví dụ tổng 200.000đ."
    needs.budget_vnd = budget
    if needs.multi:
        # An allocation like "mỗi người một hộp" is not a per-person price.
        each = re.search(
            rf"(?:{EACH})\s*(?:tối đa |không quá |dưới |khoảng |là |chỉ |có |tầm |ngân sách )*\d|(?:{MONEY})\s*(?:cho )?(?:{EACH})",
            low,
        )
        if each or (not amounts and re.search(EACH, low)):
            needs.scope = "each"
        elif re.search(r"\b(?:tổng|chung|cả (?:hai|\d+))\b", low.replace("tính tổng", "")):
            needs.scope = "total"
        if not budget:
            return needs, ASK_BUDGET
        if needs.scope == "unknown":
            return needs, ASK_SCOPE
    elif (
        not budget
        and not needs.boxes
        and normalize(text) in {"toi chua biet chon gi", "goi y", "tu van"}
    ):
        return needs, ASK_FOOD
    return needs, ""
