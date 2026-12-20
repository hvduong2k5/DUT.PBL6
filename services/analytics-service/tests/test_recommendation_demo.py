import runpy
from datetime import UTC, datetime, timedelta
from pathlib import Path


def test_demo_simulates_cart_stock_and_consent_in_memory():
    demo = runpy.run_path(str(Path(__file__).parents[1] / "dev/recommendation_demo.py"))
    now = datetime.now(UTC)
    codes = sorted(set(" ".join(demo["sets"]).split()))
    catalog = [
        dict(
            productId=sku,
            skuCode=sku,
            slug=sku,
            name=sku,
            publiclyVisible=True,
            skuActive=True,
            priceVnd=20000,
            thumbnailUrl="",
            categoryId=None,
        )
        for sku in codes
    ]
    inventory = [
        dict(
            skuCode=sku,
            skuActive=True,
            sellableUnits=3,
            eligibilityValidUntil=(now + timedelta(seconds=120)).isoformat(),
        )
        for sku in codes
    ]
    result = demo["simulate"](catalog, inventory, "demo", now)
    assert result["synthetic"] and result["baskets"] == 128
    assert result["events"] == 144 and result["profiles"] == 48
    assert len(result["results"]) == 45
    for sku, choices in result["results"].items():
        first = choices["cart"][0]
        assert first["skuCode"] != sku and first["reasonCode"] == "BOUGHT_TOGETHER"
        assert first["skuCode"] not in {row["skuCode"] for row in choices["alternate"]}
        assert choices["guest"][0]["reasonCode"] == "APPROVED_FALLBACK"
        assert choices["personalized"][0]["reasonCode"] == "SIMILAR_CUSTOMER_INTERACTIONS"
