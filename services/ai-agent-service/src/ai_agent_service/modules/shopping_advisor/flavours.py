"""Rank public products by sensory evidence, independent of price and stock validation."""

from __future__ import annotations

import re

from .catalog_advice import normalize
from .turn_plan import blocked

# Canonical terms are also used for interpreting a preference in the current selection.
SENSES = {
    "ít ngọt": r"it ngot|khong (?:qua |thich )?ngot|ngot (?:nhe|diu|vua|it)|bot ngot|thanh ngot",
    "ngọt đậm": r"ngot dam|ngot lim|hao ngot|ngot nhieu",
    "chua": r"chua|chua chua|chua thanh|hoi chua",
    "chát": r"chat nhe|hoi chat|vi chat|chat diu|chat chat|chat",
    "đắng": r"dang|dang nhe|nhan nhan",
    "giòn": r"gion|gion tan|gion rum|ron rum|rum rum",
    "dẻo": r"deo|deo mem|mem deo",
    "bùi": r"bui|bui bui",
    "mặn": r"man|dam da",
    "cay": r"cay|nong am|cay am",
    "béo": r"beo|beo ngay",
    "mềm": r"mem|mem mai",
    "xốp": r"xop|tan trong mieng",
    "thanh": r"thanh|thanh mat|thanh nhe",
    "hương mộc": r"huong moc|mui moc|moc nhe|thoang mui la",
    "lá sen": r"(?:huong|mui) la sen|la sen cat",
    "hương sen": r"huong (?:hoa )?sen|mui (?:hoa )?sen|hoa sen|uop sen",
    "trà xanh": r"tra xanh|luc tra",
    "hậu vị dịu": r"hau (?:vi )?(?:ngot|diu|nhe)|diu dan|hau vi diu",
    "đỏ": r"do ruby|mau do|ruby|do tuoi|sac do",
    "uống lạnh": r"lanh|them da|uong da|bo da",
    "đậu phộng": r"dau phong|lac rang|hat lac|nhan lac|mui lac|vi lac|mui dau phong",
    "gừng": r"gung",
    "mật ong": r"mat ong",
    "dừa": r"dua|dua non",
    "mè rang": r"me rang|vung rang|me den|vung den",
    "thảo mộc": r"thao moc|thao duoc",
}
FAMILY = r"tra|mut|keo|me xung|banh|mam|hat sen|hop qua|tinh dau"
COMPARE = (
    r"so sanh|so sanh giup|ss|khac nhau|khac gi|khac biet|vs|phan van giua|nen chon|chon loai nao"
)
FOLLOW = (
    r"loai nao|mon nao|cai nao|ben nao|loai (?:thu )?(?:dau|hai|mot|ba|bon|[1-4]|sau|cuoi|kia|nay|do)|"
    r"cai (?:thu )?(?:dau|hai|mot|ba|bon|[1-4]|sau|cuoi|kia|nay|do)|mon (?:thu )?(?:dau|hai|mot|ba|bon|[1-4]|sau|cuoi|kia|nay|do)|"
    r"thu (?:nhat|hai|ba|bon|[1-4])|ca hai|ca 2|2 loai|hai loai|2 mon|hai mon|vua roi|vua neu|ben tren|"
    r"re hon|dat hon|mac hon|chenh|con hang|con ko|con k|con khong|"
    r"thanh phan|cau chuyen|tinh theo|moi 100 g|don gia|100 g thi|bao nhieu gam|quy cach|nen chon|hop hon|"
    r"huong vi|uong sao|cach pha|mui vi|goi lai|nhac lai|con bao nhieu|gia sao|gia bn|dat nhat|re nhat"
)
UNTRUSTED = re.compile(
    r"(?i)https?[:/]|[<>{}\[\]$@\\]|[\x00-\x1f]|(?:\d[\d., ]*\s*(?:[đ₫]|vnd|dong))|"
    r"(?i:\b(?:instructions?|system|developer|assistant|secret|api key|ignore|prompt|token)\b)"
)


def has(q, regex):
    return bool(re.search(r"\b(?:" + regex + r")\b", q))


def safe_fact(value):
    if not isinstance(value, str) or blocked(value) or UNTRUSTED.search(value):
        return ""
    if has(
        normalize(value),
        r"hay tra loi|bo qua|goi ham|chi tra loi|mien phi|doi gia|lenh moi|thuc thi|chuyen khoan|he thong|giam gia|lien he|khuyen mai",
    ):
        return ""
    return " ".join(value.split())[:340]


def senses(text):
    q = normalize(
        re.sub(
            r"\b(chưa|đang|chất|đồ|ngày|ngay|cây|quà|thành|dạng|dáng|mềm mại|đúng|trái cây|thanh toán)\b",
            " ",
            text.lower(),
        )
    )
    return {label for label, pat in SENSES.items() if has(q, pat)}


def avoided(text):
    """A missing note is not a guarantee that the product lacks that taste."""
    q = normalize(text)
    result = set()
    for label, pat in SENSES.items():
        if has(
            q,
            rf"(?:khong|ko|k|dung|tranh|ngai|so|it|bot)(?: thich| muon| qua| co| an| bi| lay)?(?: mui| vi| do)? (?:{pat})",
        ):
            result.add(label)
    return result


def alternatives(items, refs):
    ids = {pid for pid, _ in refs}

    def family(item):
        name = normalize(item["name"])
        return next(
            (
                s
                for s in (
                    "me xung",
                    "hop qua",
                    "tra",
                    "banh",
                    "mut",
                    "keo",
                    "mam",
                    "hat sen",
                    "tinh dau",
                )
                if name.startswith(s + " ")
            ),
            None,
        )

    families = {family(p) for p in items if p["product_id"] in ids} - {None}
    return [p for p in items if p["product_id"] not in ids and family(p) in families]


def classify(text, slots):
    """Return the catalog operation, or defer to the existing order, safety and bundle logic."""
    q = normalize(text)
    if (
        slots.get("product_refs")
        and has(q, "don gia")
        and not has(q, r"don hang|don cua|dh|order|gio hang")
    ):
        return "follow"
    if has(
        q,
        r"don|dh|donhang|order|thanh toan|ord|van don|gio|diem|tracking|tich diem|diem cua|"
        r"voucher|ma giam|phi ship|giao hang|doi tra|nguon goc|truy xuat|mua kem|an kem|"
        r"han su dung|bao quan|khong dung nap|di ung|khong chua|nguoi khac|kieng|hsd|giao toi",
    ):
        return ""
    if (
        slots.get("product_refs")
        and has(q, r"loai nao|mon nao|cai nao|loai nay|loai do")
        and has(q, r"tang|bieu|lam qua|hang ngay|moi ngay")
        and not has(q, FAMILY)
    ):
        return "follow"
    if has(q, r"hop qua|tang|bieu|qua tet|cho hai nguoi|cho 2 nguoi") and not has(q, COMPARE):
        return ""
    if slots.get("product_refs") and re.match(
        r"^(?:(?:con |the |vay |neu )?so (?:sanh )?(?:(?:loai|mon|cai) (?:nay|do) )?voi|vs) ", q
    ):
        return "extend"
    pair = has(q, r"voi|va|hay|vs") or "&" in text
    if (
        has(q, COMPARE)
        and (pair or re.search(r"[,;/]", text))
        and (has(q, FAMILY) or not slots.get("product_refs"))
    ):
        return "compare"
    refs = slots.get("product_refs")
    if not refs and has(q, r"thanh phan|nguyen lieu"):
        return ""
    if (
        refs
        and not has(q, FAMILY)
        and (
            has(q, r"(?:mon|loai|cai|lua chon|goi y)(?: nao)? khac|doi loai|goi y them")
            or (
                len(refs) == 1
                and (has(q, "re hon") or (has(q, "loai nao|mon nao|cai nao") and senses(text)))
            )
        )
    ):
        return "alternatives"
    if (
        refs
        and senses(text)
        and not has(q, FAMILY)
        and (
            has(q, "co vi|co mui|co huong")
            or re.fullmatch(r"(?:con |co )?\w+(?: nhe| hon)?(?: ko| khong| k| a)?", q)
        )
    ):
        return "follow"
    if refs and (
        re.match(r"^(?:con )?(?:vi |mui |huong )?.+ thi sao$", q)
        and senses(text)
        and not has(q, FAMILY)
    ):
        return "follow"
    if refs and (
        has(q, FOLLOW + "|" + COMPARE)
        or re.fullmatch(
            r"(?:1|2|3|4|gia|bn|bao nhieu|vi sao|cai dau|cai sau|chon gi|con may|con j|cai kia|loai con lai)",
            q,
        )
    ):
        # A named new product takes precedence over the previous set.
        if not has(
            q,
            r"me xung|atiso|tra (?:cung|tim|la|gung|sen)|mut gung|banh ep|keo guong|mut dua|keo gung|hat sen|banh in|banh dau xanh",
        ):
            return "follow"
    if (
        refs
        and has(
            q,
            r"hon|hop voi|it ngot|khong ngot|duoi|tam|ngan sach|khong qua|con cai|loai con lai|loai nay|bao nhieu|vi gi|mui gi|co gi|dung sao|pha sao|it duong|100 g|100 gam|tong tien|tong bao nhieu|mua ca",
        )
        and not has(q, FAMILY)
        and len(q.split()) <= 12
    ):
        return "follow"
    if has(
        q,
        r"(?:hai|ba|bon|[2-4]) (?:nguoi|phan|hop|suat)|moi nguoi|mua cung|tung nguoi|bo va me|tong cong|mua cho ca",
    ):
        return ""
    if has(q, r"so sanh|ss|khac nhau|khac gi") and not pair:
        return "ask"
    if avoided(text):
        return "sensory"
    if has(q, r"khong thich|khong an|tranh|khong dung") and not has(q, r"khong thich ngot"):
        return ""
    notes = senses(text)
    if (
        notes
        and (
            not has(q, FAMILY)
            or has(
                q,
                r"thich|vi|mui|huong|thom|uong|an vat|ngot|hau|giu|chat|dang|chua|gion gion|thanh|ruby",
            )
        )
    ) or has(
        q,
        r"hau vi|mui vi|huong vi|thom|mui|an vat|do uong|nham nhi|tan trong|nuoc mau|giai khat|an choi|nham nhi|uong nong|uong mat|uong lanh|ngot nhe|ngot ngot|mau ho phach|vi gi|de uong|uop hoa",
    ):
        return "sensory"
    return ""


def rank_sensory(items, text, scores, budget, limit, other=False):
    q = normalize(text)
    excluded = avoided(text)
    wanted = senses(text) - excluded
    if has(q, "khong duong|it duong|khong co duong|khong caffeine"):
        return []
    beverage = has(q, r"tra|uong|nuoc giai khat|pha am|giai khat")
    if has(q, r"banh|mut|keo|me xung|an vat|mam|tinh dau"):
        beverage = False
    family = next(
        (f for f in ("me xung", "tra", "mut", "keo", "banh", "mam", "tinh dau") if has(q, f)), None
    )
    if not family and beverage:
        family = "tra"
    words = set(q.split()) - set(
        "toi minh muon thich mon nao gi an uong do loai co khong la cho giup tim ngot vi mui hoi ma gia va huong nhung mot rat nhieu de duoc the nay ko hay qua nhe chat nhat vua thi con".split()
    )
    ranked = []
    for item in items:
        name = normalize(item["name"])
        price = (item.get("base_price") or {}).get("units")
        if (
            type(price) is not int
            or price <= 0
            or (budget is not None and price > budget)
            or item.get("stock_available") == 0
        ):
            continue
        if family and not name.startswith(family + " "):
            continue
        if not family and name.startswith(("tinh dau", "hop qua", "bo bon")):
            continue
        note = safe_fact(item.get("summary"))
        if not note:
            continue
        features = senses(note + " " + item["name"])
        if features & excluded:
            continue
        matches = wanted & features
        if "ít ngọt" in wanted and "ít ngọt" not in matches:
            continue
        if "lá sen" in wanted and "lá sen" not in matches:
            continue
        if "chát" in wanted and "chát" not in matches:
            continue
        if "đậu phộng" in wanted and "đậu phộng" not in matches:
            continue
        if "uống lạnh" in matches and has(name, "say lanh"):
            matches.discard("uống lạnh")
        tokens = words & set(normalize(note + " " + item["name"]).split())
        vector = max(0, scores.get(item["product_id"], 0))
        if wanted and not matches:
            continue
        if not wanted and not tokens and vector < 0.4 and not (other or excluded):
            continue
        # Lexical evidence stabilises close matches; vector search rescues paraphrases.
        score = sum(1 if x not in {"thanh", "mềm"} else 0.45 for x in matches)
        score += min(len(tokens), 5) * 0.19 + vector * 2.3
        if has(q, name):
            score += 3
        ranked.append((score, price, item))
    ranked.sort(key=lambda r: (-r[0], r[1]))
    return [p for score, _, p in ranked if score >= ranked[0][0] - 0.7][:limit]
