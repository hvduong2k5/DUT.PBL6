import hashlib
import json
from datetime import UTC, datetime
from pathlib import Path

import jsonschema

from analytics_service import audit


def _shared_schema() -> Path:
    parents = Path(__file__).resolve().parents
    if len(parents) > 3:
        return parents[3] / "packages/events/schemas/audit/v1/audit_record.event.json"
    return Path("/app/contracts/audit/v1/audit_record.event.json")


SCHEMA = _shared_schema()


def entry(**overrides):
    values = {
        "entity_type": "ANALYTICS_SCOPE",
        "entity_id": "scope-omama",
        "actor_id": "11111111-1111-1111-1111-111111111111",
        "action": "ANALYTICS_DASHBOARD_VIEWED",
        "request_id": "request-1",
        "details": {"endpoint": "dashboard", "from_date": "2026-12-01", "to_date": "2026-12-20"},
        "occurred_at": datetime(2026, 12, 23, tzinfo=UTC),
    }
    values.update(overrides)
    return audit.Entry(**values)


def test_event_matches_shared_schema_and_redacts_pii():
    item = entry(
        details={
            "endpoint": "dashboard",
            "from_date": "2026-12-01",
            "customer_name": "Nguyen Van A",
            "email": "customer@example.com",
            "phone": "0909123456",
            "address": "123 Secret Street",
            "export_url": "https://minio.local/private/report.csv?signature=secret",
            "row_count": 42,
        }
    )
    after = audit._object(item.details)
    current = audit.chain_hash(audit.ZERO_HASH, item, 7, item.occurred_at, after)
    event = audit.build(
        item, "77777777-7777-4777-8777-777777777777", 7, audit.ZERO_HASH, current, after
    )

    jsonschema.validate(event, json.loads(SCHEMA.read_text(encoding="utf-8")))
    encoded = json.dumps(event)
    for pii in (
        "Nguyen Van A",
        "customer@example.com",
        "0909123456",
        "123 Secret Street",
        "signature=secret",
    ):
        assert pii not in encoded
    assert after["endpoint"] == "dashboard"
    assert after["row_count"] == 42


def test_chain_binds_previous_hash_and_state():
    item = entry()
    first = audit.chain_hash(audit.ZERO_HASH, item, 1, item.occurred_at, {"state": "A"})
    second = audit.chain_hash(first, item, 2, item.occurred_at, {"state": "B"})
    assert first != second
    assert audit.chain_hash(first, item, 2, item.occurred_at, {"state": "B"}) == second
    assert audit.chain_hash(first, item, 2, item.occurred_at, {"state": "A"}) != second


class FakeConnection:
    """Records statements and replays the previous outbox payload."""

    def __init__(self, previous=None):
        self.previous = previous
        self.inserts = []
        self.fail = None

    def execute(self, sql, params=()):
        if "INSERT INTO audit_outbox" in sql:
            if self.fail:
                raise self.fail
            self.inserts.append(params)
            return self
        return self

    def fetchone(self):
        return None if self.previous is None else {"payload": self.previous}


def test_record_uses_the_caller_connection_and_continues_the_chain():
    conn = FakeConnection()
    audit.record(conn, entry())
    first = json.loads(conn.inserts[0][5])
    assert first["type"] == audit.EVENT_TYPE
    assert first["data"]["sequence"] == 1
    assert first["data"]["prev_entity_hash"] == audit.ZERO_HASH
    assert conn.inserts[0][2] == audit.EVENT_TYPE
    assert conn.inserts[0][3] == audit.TOPIC
    assert conn.inserts[0][4] == "scope-omama"

    conn.previous = json.dumps(first)
    audit.record(conn, entry(action="ANALYTICS_METRIC_SERIES_VIEWED"))
    second = json.loads(conn.inserts[1][5])
    assert second["data"]["sequence"] == 2
    assert second["data"]["prev_entity_hash"] == first["data"]["current_entity_hash"]
    assert second["data"]["current_entity_hash"] != first["data"]["current_entity_hash"]


def test_record_failure_propagates_so_the_access_is_not_served():
    conn = FakeConnection()
    conn.fail = RuntimeError("outbox unavailable")
    try:
        audit.record(conn, entry())
    except RuntimeError as error:
        assert "outbox unavailable" in str(error)
    else:
        raise AssertionError("audit failure must abort the request")
    assert conn.inserts == []


def test_chain_hash_is_sha256_hex():
    item = entry()
    digest = audit.chain_hash(audit.ZERO_HASH, item, 1, item.occurred_at, {"state": "A"})
    assert len(digest) == 64
    assert hashlib.sha256(digest.encode()).hexdigest() != digest
