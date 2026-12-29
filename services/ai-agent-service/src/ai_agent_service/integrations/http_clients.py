"""HTTP adapters to the real business services (used when AI_FIXTURES=0).

These map the services' public APIs onto the internal interfaces the tools
use. The internal interface is the contract the agent depends on; if a
service's public shape changes, only this file changes.
"""
from __future__ import annotations

import uuid
from concurrent.futures import ThreadPoolExecutor

import httpx

from .models import OrderInfo, Product, ShippingQuote


def _client(base_url: str) -> httpx.Client:
    return httpx.Client(base_url=base_url, timeout=1.8)


def _money_vnd(value: object) -> int:
    if not isinstance(value, dict) or value.get("currency_code") != "VND":
        return 0
    units = value.get("units")
    return units if type(units) is int and value.get("nanos", 0) == 0 else 0


def _thumbnail_url(item: dict) -> str:
    direct = item.get("thumbnail_url")
    if isinstance(direct, str) and direct:
        return direct
    images = item.get("images")
    if isinstance(images, list):
        for image in images:
            if isinstance(image, str) and image:
                return image
            if isinstance(image, dict) and isinstance(image.get("url"), str):
                return image["url"]
    return ""


class HttpCatalog:
    def __init__(self, base_url: str):
        self.base_url = base_url
        self._stock_by_sku: dict[str, int] = {}

    def _map_detail(self, item: dict) -> Product | None:
        variants = item.get("variants") if isinstance(item.get("variants"), list) else []
        for candidate in variants:
            candidate_sku = candidate.get("sku_code")
            candidate_stock = candidate.get("stock_available")
            if candidate_sku and candidate_stock is not None:
                self._stock_by_sku[str(candidate_sku)] = max(0, int(candidate_stock))
        valid = [
            variant for variant in variants
            if variant.get("sku_code") and _money_vnd(variant.get("price")) > 0
        ]
        if not valid:
            return None
        available = [v for v in valid if type(v.get("stock_available")) is int
                     and v["stock_available"] > 0]
        variant = min(available or valid, key=lambda candidate: _money_vnd(candidate.get("price")))
        stock = variant.get("stock_available")
        if stock is not None:
            self._stock_by_sku[str(variant["sku_code"])] = max(0, int(stock))
        return Product(
            id=str(item.get("product_id", "")),
            sku=str(variant["sku_code"]),
            name=str(item.get("name", "")),
            price_vnd=_money_vnd(variant.get("price")),
            status="published",
            description=str(item.get("description") or item.get("summary") or ""),
            stock_available=max(0, stock) if type(stock) is int else None,
            slug=str(item.get("slug") or ""),
            thumbnail_url=_thumbnail_url(item),
            weight_gram=variant.get("weight_gram"),
            story=str(item.get("story") or ""),
        )

    def _detail(self, client: httpx.Client, id_or_slug: str) -> Product | None:
        response = client.get(f"/api/v1/products/{id_or_slug}")
        if response.status_code == 404:
            return None
        response.raise_for_status()
        data = response.json()
        item = data.get("data", data) if isinstance(data, dict) else {}
        return self._map_detail(item)

    def browse(self) -> list[dict]:
        with _client(self.base_url) as client:
            response = client.get("/api/v1/products", params={"page": 1, "page_size": 100})
            response.raise_for_status()
            return response.json()["items"]

    def details(self, items: list[dict]) -> list[dict]:
        def resolve(item):
            product = self._detail(client, item["product_id"])
            if not product or product.id != item["product_id"] or product.stock_available is None:
                return None
            return {
                **product.public_dict(),
                "stock": product.stock_available,
                "description": product.description or item.get("summary") or "",
                "story": product.story,
                "weight_gram": product.weight_gram,
                "url": f"/products/{item['slug']}",
                "thumbnail_url": item.get("thumbnail_url"),
            }

        with _client(self.base_url) as client, ThreadPoolExecutor(max_workers=4) as pool:
            return [detail for detail in pool.map(resolve, items) if detail is not None]

    def search(self, query: str = "", max_price_vnd: int | None = None, limit: int = 6):
        fetch_size = min(10, limit + 4)
        path = "/api/v1/products/search" if query else "/api/v1/products"
        params: dict = {"page": 1, "page_size": fetch_size}
        if query:
            params["query"] = query
        elif max_price_vnd is not None:
            params["max_price"] = max_price_vnd
        with _client(self.base_url) as client:
            resp = client.get(path, params=params)
            resp.raise_for_status()
            data = resp.json()
            items = data.get("items", []) if isinstance(data, dict) else []
        identifiers = [
            str(item.get("product_id") or item.get("slug") or "")
            for item in items
            if item.get("product_id") or item.get("slug")
        ]
        with ThreadPoolExecutor(max_workers=max(1, len(identifiers))) as executor:
            resolved = list(executor.map(self.get, identifiers))
        products = [
            product for product in resolved
            if product is not None
            and (max_price_vnd is None or product.price_vnd <= max_price_vnd)
        ][:limit]
        return products

    def get(self, product_id: str):
        with _client(self.base_url) as client:
            return self._detail(client, product_id)

    def popular(self, limit: int = 6):
        return self.search("", None, limit)

    def stock_for_sku(self, sku: str) -> int:
        if sku in self._stock_by_sku:
            return self._stock_by_sku[sku]
        # Unknown projections fail closed. The normal search/get paths hydrate
        # every SKU that eligibility is allowed to check.
        return 0


class HttpInventory:
    def __init__(self, catalog: HttpCatalog):
        self.catalog = catalog

    def check(self, sku: str) -> int:
        return self.catalog.stock_for_sku(sku)


class HttpOrders:
    def __init__(self, base_url: str):
        self.base_url = base_url

    def get(self, order_id: str, authorization: str | None = None):
        headers = {"Authorization": authorization} if authorization else {}
        headers["Accept"] = "application/vnd.omama.customer-mvp+json"
        with _client(self.base_url) as client:
            resolved_id = order_id.removeprefix("ORD-").lower()
            try:
                uuid.UUID(resolved_id)
            except ValueError:
                listing = client.get(
                    "/api/v1/orders", params={"limit": 100}, headers=headers
                )
                if listing.status_code in (401, 403):
                    return None
                listing.raise_for_status()
                list_data = listing.json()
                list_data = (
                    list_data.get("data", list_data)
                    if isinstance(list_data, dict)
                    else {}
                )
                match = next(
                    (
                        item for item in list_data.get("items", [])
                        if str(item.get("order_code") or item.get("code") or "").upper()
                        == order_id.upper()
                    ),
                    None,
                )
                if match is None:
                    return None
                resolved_id = str(match.get("order_id") or match.get("id") or "")
                if not resolved_id:
                    return None
            resp = client.get(f"/api/v1/orders/{resolved_id}", headers=headers)
            if resp.status_code in (401, 403, 404):
                return None
            resp.raise_for_status()
            data = resp.json()
        data = data.get("data", data)
        if str(data.get("order_id") or data.get("id") or "").lower() != resolved_id.lower():
            return None
        if data.get("order_code") and str(data["order_code"]).upper() != order_id.upper() and order_id.upper().startswith("ORD-"):
            return None
        return OrderInfo(
            id=str(data.get("order_id") or data.get("id") or resolved_id),
            customer_id=str(data.get("customer_id") or ""),
            status=str(data.get("status", "")),
            summary=_order_summary(data),
            eta=data.get("sla_due_at"),
        )


class HttpShipping:
    def __init__(self, base_url: str):
        self.base_url = base_url

    def estimate(self, province: str, weight_grams: int) -> ShippingQuote:
        # Shipping's quote contract requires a complete recipient and parcel.
        # Province and weight alone must never be turned into a fabricated fee.
        return ShippingQuote(
            fee_vnd=0,
            eta_days="",
            carrier="",
            available=False,
            reason="full_checkout_address_required",
        )


class HttpAnalytics:
    """Client for the verified Analytics recommendation contract."""

    def __init__(self, base_url: str):
        self.base_url = base_url

    def recommended(
        self, placement: str, context: dict, limit: int = 6, authorization: str | None = None
    ) -> dict:
        params: list[tuple[str, object]] = [("placement", placement), ("limit", limit)]
        if placement == "product_detail":
            params.append(("productId", context["productId"]))
            if context.get("skuCode"):
                params.append(("skuCode", context["skuCode"]))
        if placement == "cart":
            params.extend(("skuCodes", sku) for sku in context.get("skuCodes", []))
        headers = {"Authorization": authorization} if authorization else {}
        with _client(self.base_url) as client:
            resp = client.get("/api/v1/products/recommended", params=params, headers=headers)
            resp.raise_for_status()
            return resp.json()


def _order_summary(data: dict) -> str:
    snapshot = data.get("snapshot") if isinstance(data.get("snapshot"), dict) else {}
    items = snapshot.get("items") if isinstance(snapshot.get("items"), list) else []
    names = [str(item.get("product_name")) for item in items if item.get("product_name")]
    order_code = str(data.get("order_code") or data.get("code") or "")
    if names:
        return f"{order_code}: " + ", ".join(names[:3])
    return order_code or "Order status is available."
