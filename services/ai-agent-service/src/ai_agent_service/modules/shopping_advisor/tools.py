"""Tool registrations for the shopping advisor.

Backends are the fixture implementations or the HTTP clients, selected by
configuration. Handlers enforce the tool-level business rules (only
purchasable products surface; order data only ever returns to its owner).
"""
from __future__ import annotations

import asyncio
from dataclasses import dataclass
from typing import Any

from pydantic import BaseModel, Field

from ...platform.gateway import Tool, ToolContext, ToolRegistry
from .catalog_advice import normalize, rank_catalog
from .flavours import alternatives, rank_sensory
from .turn_plan import redacted


@dataclass
class Backends:
    catalog: Any
    inventory: Any
    orders: Any
    shipping: Any
    analytics: Any


class SearchProductsArgs(BaseModel):
    query: str = ""
    max_price_vnd: int | None = None
    limit: int = Field(default=5, ge=1, le=6)


class CatalogAdviceArgs(BaseModel, extra="forbid"):
    family: str = ""
    taste: str = ""
    limit: int = Field(default=4, ge=1, le=4)
    topic: str = ""
    budget: int | None = None


class PairingArgs(BaseModel, extra="forbid"):
    previous_product: str | None = None


class CheckStockArgs(BaseModel, extra="forbid"):
    sku: str


class OrderStatusArgs(BaseModel, extra="forbid"):
    order_id: str


class ShippingArgs(BaseModel):
    province: str
    weight_grams: int = Field(default=500, ge=1, le=100_000)


class RecommendationsArgs(BaseModel):
    placement: str  # product_detail | cart | home
    product_id: str | None = None
    sku_codes: list[str] = Field(default_factory=list)
    limit: int = Field(default=4, ge=1, le=6)


def build_registry(backends: Backends, catalog_index=None) -> ToolRegistry:
    registry = ToolRegistry()

    async def search_products(ctx: ToolContext, args: SearchProductsArgs) -> dict:
        products = await asyncio.to_thread(
            backends.catalog.search, args.query, args.max_price_vnd, args.limit
        )
        return {"products": [p.public_dict() for p in products]}

    async def catalog_advice(ctx: ToolContext, args: CatalogAdviceArgs) -> dict:
        items = await browse(ctx)
        if ctx.product_mode == "follow":
            by_id = {item["product_id"]: item for item in items}
            selected = [by_id[pid] for pid, sku in ctx.product_refs if pid in by_id]
            data = await resolve(ctx, selected, "")
            data["products"] = [
                p for p in data["products"] if (p["id"], p["sku"]) in ctx.product_refs
            ]
            return data
        if ctx.product_mode in ("sensory", "alternatives"):
            other = ctx.product_mode == "alternatives"
            if other:
                items = alternatives(items, ctx.product_refs)
            scores = (
                await catalog_index.scores(redacted(ctx.question), items) if catalog_index else {}
            )
            selected = rank_sensory(items, ctx.question, scores, args.budget, args.limit, other)
            return await resolve(ctx, selected, "")
        selected, topic, action = rank_catalog(items, ctx.question, args.topic, args.budget)
        return await resolve(ctx, selected[:args.limit], topic, action)

    async def browse(ctx):
        if ctx.catalog_items is None:
            ctx.catalog_items = await asyncio.to_thread(backends.catalog.browse)
        return ctx.catalog_items

    async def resolve(ctx, selected, topic, action="search"):
        products = await asyncio.to_thread(backends.catalog.details, selected) if selected else []
        if ctx.current_stock is None:
            ctx.current_stock = {}
        ctx.current_stock.update({p["sku"]: p["stock"] for p in products})
        return {"products": products, "topic": topic, "action": action}

    async def by_preference(ctx, args, *, boxes):
        matches = []
        items = await browse(ctx)
        if boxes:
            query = f" {normalize(ctx.question)} "
            exact = [item for item in items if item["name"].lower().startswith("hộp quà")
                     and f" {normalize(item['name'])} " in query]
            if exact:
                return await resolve(ctx, exact[:1], normalize(exact[0]["name"]))
        for item in items:
            name = item["name"].lower()
            if name.startswith("hộp quà") != boxes:
                continue
            description = (item.get("summary") or "").lower()
            text = f"{name} {description}"
            if args.family and not (args.family in text if boxes else name.startswith(args.family)):
                continue
            if args.taste and args.taste not in text:
                continue
            price = (item.get("base_price") or {}).get("units")
            if type(price) is int and price > 0 and item.get("stock_available") != 0:
                matches.append((price, item))
        matches.sort(key=lambda pair: pair[0])
        topic = "qua" if boxes else normalize(args.family or args.taste)
        return await resolve(ctx, [item for _, item in matches[:args.limit]], topic)

    async def find_gifts(ctx, args):
        return await by_preference(ctx, args, boxes=True)

    async def match_preferences(ctx, args):
        return await by_preference(ctx, args, boxes=False)

    async def basket_advice(ctx: ToolContext, args: PairingArgs) -> dict:
        """Read aggregate relationships only. Never pass a principal to the cart lookup."""
        items = await browse(ctx)
        query = f" {normalize(ctx.question)} "
        named = [row for row in items if f" {normalize(row['name'])} " in query]
        if not named and args.previous_product:
            named = [row for row in items if row["product_id"] == args.previous_product]
        if len(named) != 1:
            return {"clarify": True}
        anchor = await resolve(ctx, named, "")
        if not anchor["products"] or anchor["products"][0]["stock"] < 1:
            return {"clarify": True}
        base = anchor["products"][0]
        sku = base["sku"]
        response = await asyncio.to_thread(
            backends.analytics.recommended, "cart", {"skuCodes": [sku]}, 6, None,
        )
        # Resolve only IDs found in public Catalog. Analytics cannot set a price,
        # product URL, name or availability, or request an arbitrary detail path.
        public = {item["product_id"]: item for item in items}
        ranked = {}
        for row in response.get("items", [])[:6]:
            if not isinstance(row, dict):
                continue
            pid, code = row.get("productId"), row.get("skuCode")
            if (isinstance(pid, str) and pid in public and isinstance(code, str)
                    and pid != base["id"] and code != sku and pid not in ranked):
                ranked[pid] = code
        result = await resolve(ctx, [public[pid] for pid in ranked][:4], "")
        result["products"] = [
            item for item in result["products"] if item["sku"] == ranked.get(item["id"])
        ]
        result["anchor"] = base
        return result

    async def check_stock(ctx: ToolContext, args: CheckStockArgs) -> dict:
        if ctx.current_stock is not None:
            return {"sku": args.sku, "available": ctx.current_stock[args.sku]}
        available = await asyncio.to_thread(backends.inventory.check, args.sku)
        return {"sku": args.sku, "available": available}

    async def get_order_status(ctx: ToolContext, args: OrderStatusArgs) -> dict:
        order = await asyncio.to_thread(backends.orders.get, args.order_id, ctx.authorization)
        # Never leak existence: another customer's order looks exactly like
        # a non-existent one.
        if order is None or (order.customer_id and order.customer_id != ctx.customer_id):
            return {"found": False}
        return {
            "found": True,
            "order_id": order.id,
            "status": order.status,
            "summary": order.summary,
            "eta": order.eta,
        }

    async def estimate_shipping(ctx: ToolContext, args: ShippingArgs) -> dict:
        quote = await asyncio.to_thread(
            backends.shipping.estimate, args.province, args.weight_grams
        )
        return {
            "available": quote.available,
            "reason": quote.reason,
            "fee_vnd": quote.fee_vnd,
            "eta_days": quote.eta_days,
            "carrier": quote.carrier,
        }

    async def get_recommendations(ctx: ToolContext, args: RecommendationsArgs) -> dict:
        context: dict = {}
        if args.placement == "product_detail" and args.product_id:
            context["productId"] = args.product_id
        if args.placement == "cart":
            context["skuCodes"] = args.sku_codes
        result = await asyncio.to_thread(
            backends.analytics.recommended,
            args.placement,
            context,
            args.limit,
            ctx.authorization,
        )
        return {"items": result.get("items", []), "strategy": result.get("strategy", "")}

    registry.register(Tool("basket_advice", "Read public cart suggestions verified by Catalog",
                           PairingArgs, basket_advice))
    registry.register(Tool("find_gifts", "Read gift boxes and their contents",
                           CatalogAdviceArgs, find_gifts))
    registry.register(Tool("match_preferences", "Read products by family and taste",
                           CatalogAdviceArgs, match_preferences))
    registry.register(Tool("catalog_advice", "Rank and resolve live storefront products",
                           CatalogAdviceArgs, catalog_advice))
    registry.register(Tool("search_products", "Search purchasable public products",
                           SearchProductsArgs, search_products))
    registry.register(Tool("check_stock", "Check real stock for a SKU",
                           CheckStockArgs, check_stock))
    registry.register(Tool("get_order_status", "Order status of the caller's own order",
                           OrderStatusArgs, get_order_status, requires_customer=True))
    registry.register(Tool("estimate_shipping", "Estimate shipping fee",
                           ShippingArgs, estimate_shipping))
    registry.register(Tool("get_recommendations", "Analytics-backed product recommendations",
                           RecommendationsArgs, get_recommendations))
    return registry
