import json
from contextlib import contextmanager
from datetime import UTC, datetime, timedelta
from types import SimpleNamespace

import pytest

from analytics_service.recommendation.models import Config
from analytics_service.recommendation.store import Error, Store

NOW = datetime(2026, 12, 14, tzinfo=UTC)


def row(age=0, expires=300):
    return {
        "source_revision": 7,
        "source_as_of": NOW - timedelta(seconds=age),
        "manifest": {"expiresAt": (NOW + timedelta(seconds=expires)).isoformat(), "recordCount": 0},
        "records": [{"customerPrincipalId": "must-not-appear-in-diagnostics"}],
    }


@pytest.fixture
def store():
    return Store(Config("unused", "fixture", "fixture", "fixture", b"fixture-only"))


@pytest.mark.parametrize(
    "source,age,expires,expected",
    [
        ("catalog", 600, 1, "FRESH"),
        ("catalog", 601, 1, "STALE"),
        ("sellability", 120, 1, "FRESH"),
        ("sellability", 121, 1, "STALE"),
        ("sellability", 0, 0, "EXPIRED"),
        ("catalog", 0, -1, "EXPIRED"),
    ],
)
def test_status_matches_serving_freshness_boundaries(store, source, age, expires, expected):
    sources = {"catalog": row(), "sellability": row()}
    sources[source] = row(age, expires)
    status = store.source_status(sources, NOW)
    assert status[source]["state"] == expected
    assert status[source]["recordCount"] == 0
    if expected == "FRESH":
        store.check_sources(sources, NOW)
    else:
        with pytest.raises(Error, match="RECOMMENDATION_SOURCE_UNAVAILABLE"):
            store.check_sources(sources, NOW)


def test_missing_required_sources_are_explicit_and_still_unavailable(store):
    status = store.source_status({}, NOW)
    assert status["catalog"] == {"state": "MISSING", "maxAgeSeconds": 600}
    assert status["sellability"] == {"state": "MISSING", "maxAgeSeconds": 120}
    with pytest.raises(Error):
        store.check_sources({}, NOW)


def test_optional_purchase_history_does_not_block_public_recommendations(store):
    sources = {"catalog": row(), "sellability": row(), "completed_baskets": row(1801)}
    assert store.source_status(sources, NOW)["completed_baskets"]["state"] == "STALE"
    store.check_sources(sources, NOW)
    del sources["completed_baskets"]
    store.check_sources(sources, NOW)


def test_diagnostics_exclude_records_credentials_and_customer_identifiers(store):
    encoded = json.dumps(store.source_status({"catalog": row()}, NOW))
    assert "must-not-appear-in-diagnostics" not in encoded
    assert "records" not in encoded
    assert "fixture-only" not in encoded


def test_status_command_is_read_only_and_omits_purchase_records(store, monkeypatch, capsys):
    from analytics_service.recommendation import jobs

    class ReadOnlyConnection:
        def execute(self, query, params):
            assert query.lstrip().startswith("SELECT")
            return self

        def fetchone(self):
            return None

    @contextmanager
    def connect():
        yield ReadOnlyConnection()

    def sources(conn, baskets=True):
        assert baskets is False
        return {"catalog": row(), "sellability": row(expires=0)}

    monkeypatch.setattr(store, "connect", connect)
    monkeypatch.setattr(store, "sources", sources)
    monkeypatch.setattr(jobs.Config, "load", classmethod(lambda cls: store.config))
    monkeypatch.setattr(jobs, "Store", lambda config: store)
    monkeypatch.setattr(jobs, "datetime", SimpleNamespace(now=lambda timezone: NOW))
    jobs.run("recommendation-status")
    result = json.loads(capsys.readouterr().out)
    assert result["requiredSourcesReady"] is False
    assert result["sources"]["sellability"]["state"] == "EXPIRED"
    assert "must-not-appear" not in json.dumps(result)
