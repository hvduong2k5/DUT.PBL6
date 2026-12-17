"""Catalog-backed customer turns with real HTTP adapter shapes and no AWS calls."""

from dataclasses import replace
from unittest.mock import AsyncMock

import httpx
import pytest

from ai_agent_service.config import Settings
from ai_agent_service.integrations import http_clients
from ai_agent_service.main import create_app
from ai_agent_service.modules.shopping_advisor.catalog_advice import budget_for, rank_catalog
from ai_agent_service.platform.auth import Principal
from ai_agent_service.providers.llm import ProviderError

ITEMS = [
    {
        "name": name,
        "product_id": str(i),
        "slug": f"tea-{i}",
        "thumbnail_url": f"https://pbl.npanhbao.dev/images/catalog/v1/tea-{i}.webp",
        "summary": summary,
        "base_price": {"currency_code": "VND", "units": price},
        "stock_available": 3,
    }
    for i, (name, price, summary) in enumerate(
        [
            ("Trà cung đình G8", 88000, "Trà thảo mộc dạng rời."),
            ("Trà lá sen", 105000, "Vị thanh, thích hợp cho người thích trà ít ngọt."),
            ("Trà tim sen", 45000, "Hậu vị dịu."),
            ("Mứt gừng · 200 g", 35000, "Vị cay ấm."),
            ("Hộp quà Đoàn Viên", 119000, "Mè xửng và trà."),
        ]
    )
]


@pytest.mark.parametrize(
    "text,indices",
    [
        ("tra cung dinh g8 gia bao nhieu", [0]),
        ("Tư vấn trà sen giúp tôi", [2, 1]),
        ("Tôi thích ăn cay", [3]),
        ("Gợi ý trà ít ngọt", [1]),
        ("Tìm quà tặng mẹ 200k", [4]),
        ("Trà dưới 88.000 đ", [2]),
        ("mứt gừng 200g", [3]),
        ("Tôi muốn mua cà phê", []),
    ],
)
def test_catalog_matches(text, indices):
    budget, _ = budget_for(text, {})
    found, _, _ = rank_catalog(ITEMS, text, "", budget)
    assert found == [ITEMS[i] for i in indices]


def test_price_is_not_budget():
    assert budget_for("Giá trà là 100.000đ", {})[0] is None
    assert budget_for("Không giới hạn", {"budget_vnd": 50000})[0] is None


@pytest.mark.asyncio
async def test_shopping_turns(monkeypatch):
    from ai_agent_service.main import build_backends
    from ai_agent_service.modules.shopping_advisor.tools import build_registry
    from ai_agent_service.modules.shopping_advisor.workflow import ShoppingAdvisor
    from ai_agent_service.platform.gateway import ToolGateway

    stock = 5

    def transport(request):
        if request.url.path == "/api/v1/products":
            return httpx.Response(200, json={"items": ITEMS})
        index = int(request.url.path.split("/")[-1])
        item = ITEMS[index]
        variant = {
            "price": item["base_price"],
            "sku_code": f"SKU-{index}",
            "stock_available": stock,
        }
        return httpx.Response(200, json={**item, "variants": [variant]})

    monkeypatch.setattr(
        http_clients,
        "_client",
        lambda url: httpx.Client(base_url=url, transport=httpx.MockTransport(transport)),
    )
    settings = Settings(catalog_advisor=True)
    app = create_app(settings)
    store = app.state.store
    conv = store.create("guest", None, 15, guest_token_hash="0" * 64)
    llm = AsyncMock()
    llm.generate.side_effect = ProviderError("unavailable")
    backends = build_backends(replace(settings, fixtures_mode=False))
    advisor = ShoppingAdvisor(
        llm,
        ToolGateway(build_registry(backends), timeout_seconds=2),
        app.state.knowledge,
        settings,
    )

    async def cards(text):
        events = [
            event async for event in advisor.turn_events(store, conv, Principal(None, True), text)
        ]
        assert events[-1]["type"] == "done"
        return next((e["cards"] for e in events if e["type"] == "product_cards"), [])

    (first,) = await cards("Trà cung đình G8")
    assert first["stock"] == 5 and first["price_vnd"] == 88000
    assert first["url"] == "/products/tea-0" and first["thumbnail_url"] == ITEMS[0]["thumbnail_url"]
    (alternative,) = await cards("Có loại rẻ hơn không?")
    assert alternative["name"] == "Trà tim sen"
    llm.generate.assert_not_awaited()

    advisor.settings = replace(settings, llm_provider="bedrock", bedrock_credentials_present=True)
    assert await cards("trà dưới 100k")
    llm.generate.assert_awaited_once()
    stock = None
    assert not await cards("trà dưới 100k")
    stock = 0
    assert not await cards("Trà cung đình G8")
