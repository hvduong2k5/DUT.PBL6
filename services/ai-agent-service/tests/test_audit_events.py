import json
import re
from datetime import UTC, datetime
from pathlib import Path

from ai_agent_service.platform import audit_events


def _shared_schema() -> Path:
    parents = Path(__file__).resolve().parents
    if len(parents) > 3:
        return parents[3] / "packages/events/schemas/audit/v1/audit_record.event.json"
    return Path("/app/contracts/audit/v1/audit_record.event.json")


SCHEMA = _shared_schema()


def entry(**overrides):
    values = {
        "entity_type": "AI_AGENT_RUN",
        "entity_id": "run-1",
        "actor_id": "ai-agent-service",
        "action": "AI_TOOL_CALL",
        "request_id": "request-1",
        "details": {"tool": "catalog_search", "status": "success", "latency_ms": 12},
        "occurred_at": datetime(2026, 12, 23, tzinfo=UTC),
    }
    values.update(overrides)
    return audit_events.Entry(**values)


def validate(value, schema, pointer="$"):
    """Walks required/properties/type/enum/pattern from the shared schema."""
    if "enum" in schema:
        assert value in schema["enum"], pointer
    kind = schema.get("type")
    checks = {
        "object": lambda v: isinstance(v, dict),
        "array": lambda v: isinstance(v, list),
        "string": lambda v: isinstance(v, str),
        "integer": lambda v: isinstance(v, int) and not isinstance(v, bool),
        "number": lambda v: isinstance(v, (int, float)) and not isinstance(v, bool),
        "boolean": lambda v: isinstance(v, bool),
    }
    if kind in checks:
        assert checks[kind](value), f"{pointer} is not {kind}"
    if "pattern" in schema and isinstance(value, str):
        assert re.fullmatch(schema["pattern"], value), pointer
    if not isinstance(value, dict):
        return
    for name in schema.get("required", []):
        assert name in value, f"{pointer} misses {name}"
    for name, child in schema.get("properties", {}).items():
        if name in value:
            validate(value[name], child, f"{pointer}.{name}")


def test_event_matches_shared_schema_and_redacts_pii():
    item = entry(
        details={
            "tool": "catalog_search",
            "status": "success",
            "customer_name": "Nguyen Van A",
            "email": "customer@example.com",
            "phone": "0909123456",
            "address": "123 Secret Street",
            "source_url": "https://minio.local/private/file?signature=secret",
            "args": {"query": "secret customer question"},
            "result_count": 3,
        }
    )
    after = audit_events._object(item.details)
    current = audit_events.chain_hash(audit_events.ZERO_HASH, item, 7, item.occurred_at, after)
    event = audit_events.build(
        item, "77777777-7777-4777-8777-777777777777", 7, audit_events.ZERO_HASH, current, after
    )

    validate(event, json.loads(SCHEMA.read_text(encoding="utf-8")))
    encoded = json.dumps(event)
    for pii in (
        "Nguyen Van A",
        "customer@example.com",
        "0909123456",
        "123 Secret Street",
        "signature=secret",
        "secret customer question",
    ):
        assert pii not in encoded
    assert after["tool"] == "catalog_search"
    assert after["result_count"] == 3


def test_chain_binds_previous_hash_and_state():
    item = entry()
    first = audit_events.chain_hash(
        audit_events.ZERO_HASH, item, 1, item.occurred_at, {"state": "A"}
    )
    second = audit_events.chain_hash(first, item, 2, item.occurred_at, {"state": "B"})
    assert first != second
    assert audit_events.chain_hash(first, item, 2, item.occurred_at, {"state": "B"}) == second
    assert audit_events.chain_hash(first, item, 2, item.occurred_at, {"state": "A"}) != second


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

    def fetchone(self):
        return None if self.previous is None else {"payload": self.previous}


def test_record_uses_the_caller_connection_and_continues_the_chain():
    conn = FakeConnection()
    audit_events.record(conn, entry())
    first = json.loads(conn.inserts[0][5])
    assert first["type"] == audit_events.EVENT_TYPE
    assert first["data"]["sequence"] == 1
    assert first["data"]["prev_entity_hash"] == audit_events.ZERO_HASH
    assert conn.inserts[0][2] == audit_events.EVENT_TYPE
    assert conn.inserts[0][3] == audit_events.TOPIC
    assert conn.inserts[0][4] == "run-1"

    conn.previous = json.dumps(first)
    audit_events.record(conn, entry(action="AI_HISTORY_CONSENT_UPDATED"))
    second = json.loads(conn.inserts[1][5])
    assert second["data"]["sequence"] == 2
    assert second["data"]["prev_entity_hash"] == first["data"]["current_entity_hash"]
    assert second["data"]["current_entity_hash"] != first["data"]["current_entity_hash"]


def test_record_failure_propagates_so_the_change_rolls_back():
    conn = FakeConnection()
    conn.fail = RuntimeError("outbox unavailable")
    try:
        audit_events.record(conn, entry())
    except RuntimeError as error:
        assert "outbox unavailable" in str(error)
    else:
        raise AssertionError("audit failure must abort the transaction")
    assert conn.inserts == []
