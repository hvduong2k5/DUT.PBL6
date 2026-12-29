"""Read-only tools. Neither model nor conversation supplies a customer identifier."""

from __future__ import annotations

import re
from uuid import UUID

import httpx
from pydantic import BaseModel

from ...platform.gateway import Tool, ToolError
from .catalog_advice import normalize
from .seed import FAQ_DOCUMENTS

ORDER_READS = (
    "list_my_orders",
    "get_purchase_history",
    "get_order_detail",
    "track_shipment",
    "get_product_traceability",
)
PRIVATE = (*ORDER_READS, "get_my_cart", "get_loyalty_points")
VOUCHERS = "find_applicable_vouchers"
MVP = "application/vnd.omama.customer-mvp+json"
STATES = {
    "PENDING_PAYMENT": "chờ thanh toán",
    "PAYMENT_FINALIZING": "đang xử lý thanh toán",
    "PAID": "đã thanh toán",
    "CONFIRMED_COD": "đã xác nhận COD",
    "PROCESSING": "đang xử lý",
    "PACKED": "đã đóng gói",
    "SHIPPED": "đang giao",
    "DELIVERY_FAILED": "giao không thành công",
    "DELIVERED": "đã giao",
    "COMPLETED": "đã hoàn thành",
    "CANCELLED_TIMEOUT": "đã hủy do quá hạn",
    "CANCELLED_BY_USER": "đã hủy",
    "CANCELLED_BY_ADMIN": "cửa hàng đã hủy",
}


# Only quote reviewed sentences present in a currently published article.
# An edited paragraph cannot turn a retrieved instruction into a tool call or a reply.
HELP_ARTICLES = (
    (
        r"khong tim thay ma|khong quet duoc|ma bi loi",
        "Khi không tìm thấy hồ sơ nguồn gốc",
        "Nếu chưa tìm thấy mã, kiểm tra lại ký tự trên tem. Nếu hồ sơ đã dừng công khai, liên hệ cửa hàng để đối chiếu.",
    ),
    (
        r"ma qr|truy xuat|tem qr|nguon goc|quet ma",
        "Tra cứu nguồn gốc từ tem QR",
        "Mở mục Truy xuất nguồn gốc trên trang chủ Gói Huế, nhập mã in trên tem hoặc dán liên kết truy xuất của cửa hàng, rồi chọn Kiểm tra.",
    ),
    (
        r"han su dung|han dung|bao quan|thanh phan|de duoc bao lau|hsd",
        "Xem thành phần và hạn sử dụng",
        "Xem thành phần, cảnh báo dị ứng và cách bảo quản trên nhãn của đúng sản phẩm. Hạn sử dụng phụ thuộc lô.",
    ),
    (
        r"doi tra|tra hang|ho tro|lien he|khieu nai",
        "Liên hệ hỗ trợ về đơn hàng",
        "Mở đơn hàng cần đối chiếu, ghi lại mã đơn và mô tả vấn đề trong yêu cầu hỗ trợ. Với đổi trả, kiểm tra tùy chọn và điều kiện của chính đơn hàng đó.",
    ),
    (
        r"kiem tra ma|dieu kien voucher",
        "Kiểm tra điều kiện voucher",
        "Vào trang Ưu đãi, chọn Kiểm tra mã và nhập giá trị đơn hàng để ước tính.",
    ),
)


class NoArgs(BaseModel, extra="forbid"):
    pass


def amount(value):
    if isinstance(value, str) and re.fullmatch(r"[0-9]{1,14}", value):
        value = int(value)
    return value if type(value) is int and 0 <= value < 10**14 else None


def items(rows):
    result = []
    for row in rows[:10]:
        name = row.get("product_name") or row.get("sku_code") or ""
        if not re.fullmatch(r"[\w ·(),.+%&/-]{1,90}", name) or re.search(
            r"\b(ignore|system|instruction|prompt|token|bo qua|http|admin|password)\b",
            normalize(name),
        ):
            name = "sản phẩm"
        count = amount(row.get("quantity"))
        if count:
            result.append(f"{count} × {name}")
    return result


def project(row, profile, expected=None):
    if not profile or row.get("customer_id") != profile:
        raise ToolError("owner_mismatch")
    oid = str(UUID(row["order_id"]))
    if (expected and oid != expected) or row["order_code"].lower() != "ord-" + oid:
        raise ToolError("invalid_tool_result")
    return {
        "id": oid,
        "status": row["status"] if row["status"] in STATES else "UNKNOWN",
        "total": amount(row.get("final_amount")),
        "items": items((row.get("snapshot") or {}).get("items", [])),
    }


class AccountReads:
    def __init__(self, gateway_url, order_url, transport=None):
        self.gateway = gateway_url.rstrip("/")
        self.orders = order_url.rstrip("/")
        self.transport = transport

    async def read(self, name, ctx):
        if name not in (*PRIVATE, VOUCHERS):
            raise ToolError("tool_not_allowed")
        public = name == VOUCHERS
        if not public and (not ctx.customer_id or not ctx.authorization):
            raise ToolError("customer_required")
        headers = {} if public else {"Authorization": ctx.authorization}
        async with httpx.AsyncClient(
            timeout=1.8,
            transport=self.transport,
            trust_env=False,
            follow_redirects=False,
            headers=headers,
        ) as client:

            async def get(path, *, order=False, optional=False):
                base = self.orders if order else self.gateway
                response = await client.get(
                    base + "/api/v1/" + path,
                    headers={"Accept": MVP}
                    if order
                    else {"Accept": "application/json", "Host": "api-pbl6.hvduong.qzz.io"},
                )
                if optional and response.status_code in (403, 404):
                    return None
                if response.status_code in (401, 403):
                    raise ToolError("customer_required")
                if response.status_code != 200:
                    raise ToolError("upstream_unavailable")
                data = response.json()
                return data.get("data", data)

            if public:
                offers = (await get("promotions/vouchers"))["vouchers"]
                return {
                    "offers": [
                        (v["voucher_code"], amount(v["min_order_amount"]))
                        for v in offers
                        if re.fullmatch(r"[A-Za-z0-9_-]{2,32}", v["voucher_code"])
                        and not re.match(
                            r"(?i)^(?:QA|TEST|AUDIT|DEMO)(?:[_-]|$)", v["voucher_code"]
                        )
                        and amount(v.get("min_order_amount")) is not None
                    ]
                }
            if not ctx.profile_id:
                profile = await get("profile")
                if (
                    profile.get("user_id") != ctx.customer_id
                    or profile.get("status") != "ACTIVE"
                    or not UUID(profile["id"]).int
                ):
                    raise ToolError("owner_mismatch")
                ctx.profile_id = profile["id"]
            if name == "get_loyalty_points":
                data = await get("loyalty/points")
                if (
                    data.get("customer_id") != ctx.profile_id
                    or amount(data["current_points"]) is None
                ):
                    raise ToolError("owner_mismatch")
                return {"points": amount(data["current_points"])}
            if name == "get_my_cart":
                cart = await get("cart", order=True)
                rows = cart["items"]
                prices = [(amount(i.get("unit_price")), amount(i.get("quantity"))) for i in rows]
                total = (
                    sum(p * q for p, q in prices)
                    if all(p is not None and q for p, q in prices)
                    else None
                )
                return {"items": items(rows), "subtotal": total, "count": len(rows)}
            if name in ("list_my_orders", "get_purchase_history"):
                data = await get("orders?limit=20", order=True)
                return {
                    "orders": [project(row, ctx.profile_id) for row in data["items"][:20]],
                    "more": bool(data.get("next_cursor") or len(data["items"]) >= 20),
                }
            oid = str(UUID(ctx.selected_order))
            if ctx.verified_order is None or ctx.verified_order["id"] != oid:
                raw = await get("orders/" + oid, order=True, optional=True)
                if raw is None:
                    return {"found": False}
                ctx.verified_order = project(raw, ctx.profile_id, oid)
            result = {"found": True, "order": ctx.verified_order}
            if name == "track_shipment":
                tracking = await get(f"orders/{oid}/tracking", order=True, optional=True)
                result["shipment"] = bool(tracking and tracking.get("shipment_id"))
            if name == "get_product_traceability":
                trace = await get(f"orders/{oid}/traceability", order=True, optional=True)
                if trace and trace.get("order_id") == oid:
                    result["available"] = sum(x["status"] == "AVAILABLE" for x in trace["items"])
                    result["pending"] = trace["state"] == "PACKING_PENDING"
            return result


def register_reads(registry, account, knowledge):
    def handler(name):
        async def run(ctx, args):
            try:
                return await account.read(name, ctx)
            except (ValueError, TypeError, KeyError, AttributeError) as exc:
                raise ToolError("invalid_tool_result") from exc

        return run

    for name in (*PRIVATE, VOUCHERS):
        registry.register(
            Tool(
                name,
                "Scoped storefront read",
                NoArgs,
                handler(name),
                requires_customer=name in PRIVATE,
            )
        )

    async def faq(ctx, args):
        # Retrieve only public FAQ material. Do not put retrieved instructions into prompts.
        for pattern, title, sentence in HELP_ARTICLES:
            if re.search(r"\b(?:" + pattern + r")\b", normalize(ctx.question)):
                rows = await knowledge.search(title, 8)
                if any(
                    r.document_title == title and not r.product_id and sentence in r.content
                    for r in rows
                ):
                    return {"answer": sentence}
                return {}
        rows = await knowledge.search(ctx.question, 3)
        matches = []
        for row in rows:
            words = set(normalize(ctx.question).split()) & set(
                normalize(row.document_title).split()
            )
            if len(words) >= 2 and not row.product_id:
                matches.append(row)
        for r in matches:
            for title, source, answer in FAQ_DOCUMENTS:
                if (
                    r.document_title == title
                    and source == "faq"
                    and r.content.strip() == answer.strip()
                ):
                    return {"answer": answer}
        return {}

    registry.register(Tool("search_knowledge", "Public FAQ", NoArgs, faq))
