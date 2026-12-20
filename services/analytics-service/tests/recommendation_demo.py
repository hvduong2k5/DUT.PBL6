"""Build a synthetic model in memory. Only public Catalog and Inventory inputs are needed."""

import json
from datetime import UTC, datetime, timedelta
from pathlib import Path
from uuid import NAMESPACE_URL, uuid5

from analytics_service.recommendation import engine
from analytics_service.recommendation.models import Config
from analytics_service.recommendation.sources import read_snapshot

sets = [
    "OM-TR-01 OM-MX-01 OM-BA-03",
    "OM-TR-02 OM-MX-02 OM-BA-02",
    "OM-TR-03 OM-MX-03 OM-BA-01",
    "OM-TR-04 OM-MU-01 OM-KS-05",
    "OM-TR-05 OM-MU-03 OM-KS-03",
    "OM-TR-06 OM-MU-05 OM-BA-04",
    "OM-TR-07 OM-MU-02 OM-KS-04",
    "OM-HQ-02 OM-MX-04 OM-MX-07",
    "OM-HQ-03 OM-BA-05 OM-MX-05",
    "OM-HQ-04 OM-KS-06 SKU-011-150",
    "OM-HQ-01 OM-KS-01 MX-500",
    "SKU-009-500 SKU-002-200 SKU-006-300",
    "OM-KS-02 OM-MU-04 OM-MU-07",
    "OM-MX-06 OM-MX-08 OM-MU-06",
    "OM-DS-01 OM-DS-02 OM-HQ-02",
    "OM-DS-03 OM-BA-03 OM-BA-04",
]


def simulate(catalog, inventory, warehouse, now):
    codes = set(" ".join(sets).split())
    lookup = {
        item["skuCode"]: dict(item, fallbackRank=rank)
        for rank, item in enumerate(catalog, 1)
        if item["skuCode"] in codes
    }
    if lookup.keys() != codes:
        raise ValueError("Demo SKU missing from catalog")
    baskets = []
    for group in sets:
        for i in range(8):
            oid = str(uuid5(NAMESPACE_URL, f"offline-demo/{group}/{i}"))
            baskets.append(
                dict(
                    recordKey="order:" + oid,
                    orderId=oid,
                    orderVersion=1,
                    cohort="order-core-1",
                    channel="D2C_WEB",
                    warehouseId=warehouse,
                    completedAt=(now - timedelta(days=i + 1)).isoformat(),
                    eligible=True,
                    eligibilityReason=None,
                    customerPrincipalId=None,
                    identityMappingVersion=None,
                    items=[dict(skuCode=s, quantityAtCompletion=1) for s in sorted(group.split())],
                )
            )
    signals, consents = [], {}
    for i, group in enumerate(sets):
        for j in range(3):
            subject = f"demo-{i}-{j}"
            consents[subject] = dict(version=1, enabled=True, granted_at=now - timedelta(days=10))
            for k, sku in enumerate(group.split()):
                signals.append(
                    dict(
                        subject_key=subject,
                        sku_code=sku,
                        consent_version=1,
                        effective_at=now - timedelta(hours=k + 1),
                        event_type="VIEW_ITEM" if k else "ADD_TO_CART",
                    )
                )
    profiles = engine.history(signals, [], consents, now)

    stock = engine.eligible_catalog(list(lookup.values()), inventory, now)
    model = {
        "basket": engine.pairs(baskets, lookup),
        "collaborative": engine.collaborative(profiles),
    }
    results = {}
    for sku in sorted(stock):

        def suggest(place, available, weights=None):
            ctx = dict(productId=lookup[sku]["productId"], skuCode=sku, skuCodes=[sku])
            rows, _ = engine.ranked_candidates(
                place, lookup, model, ctx, weights or {}, available, {}
            )
            exclude = set() if place == "home" else {ctx["productId"]}
            return engine.select(rows, available, exclude, 4)

        pair = suggest("cart", stock)
        without = {k: v for k, v in stock.items() if not pair or k != pair[0]["skuCode"]}
        results[sku] = dict(
            cart=pair,
            alternate=suggest("cart", without),
            related=suggest("product_detail", stock),
            guest=suggest("home", stock),
            personalized=suggest("home", stock, {sku: 1}),
        )
    return dict(
        synthetic=True,
        baskets=len(baskets),
        events=len(signals),
        profiles=len(profiles),
        results=results,
    )


def main():
    root = Path("/demo")
    now = datetime.now(UTC)
    manifest = json.loads(next((root / "catalog-service").glob("*/manifest.json")).read_bytes())
    cfg = Config("", manifest["scopeId"], manifest["warehouseId"], "demo", b"", export_root=root)

    def load(owner, age):
        (path,) = (root / owner).glob("*")
        snapshot, records = read_snapshot(path, cfg, now)
        if now - snapshot.sourceAsOf > timedelta(seconds=age):
            raise ValueError("Stale demo source")
        return records

    print(
        json.dumps(
            simulate(
                load("catalog-service", cfg.catalog_age),
                load("inventory-service", cfg.inventory_age),
                cfg.warehouse,
                now,
            )
        )
    )


if __name__ == "__main__":
    main()
