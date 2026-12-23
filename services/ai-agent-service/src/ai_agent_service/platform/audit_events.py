"""Shared AuditRecordEvent producer for the AI Agent Service.

Sensitive admin actions (knowledge ingestion), personal-data preference
changes (history consent) and business-data tool calls append
vn.omama.audit.record.v1 to audit_outbox in the same database transaction as
the local change. The payload carries identifiers, enums and counts only:
prompt text, tool arguments, customer content and secrets are never exported.
"""

from __future__ import annotations

import hashlib
import json
import secrets
from dataclasses import dataclass, field
from datetime import UTC, datetime
from uuid import uuid4

EVENT_TYPE = "vn.omama.audit.record.v1"
TOPIC = "audit.events.v1"
SOURCE = "https://omama.vn/services/ai-agent-service"
ZERO_HASH = "0" * 64

PII_KEYS = frozenset(
    {
        "email",
        "mail",
        "phone",
        "phonenumber",
        "fullname",
        "name",
        "address",
        "subject",
        "idpsubject",
        "password",
        "token",
        "accesstoken",
        "refreshtoken",
        "secret",
        "signedurl",
        "url",
        "ipaddress",
        "ip",
        "contact",
        "contactname",
        "content",
        "message",
        "prompt",
        "args",
        "arguments",
    }
)


@dataclass(frozen=True)
class Entry:
    """One sensitive AI action. Details carry identifiers and enums only."""

    entity_type: str
    entity_id: str
    actor_id: str
    action: str
    outcome: str = "SUCCESS"
    change_reason: str = ""
    request_id: str = ""
    details: dict = field(default_factory=dict)
    occurred_at: datetime | None = None


def redact(value, depth=0):
    """Keeps identifiers, enums and counts while dropping personal data and URLs."""
    if value is None or depth > 4:
        return None
    if isinstance(value, str):
        if not value.strip() or "@" in value or value.lower().startswith(("http://", "https://")):
            return None
        return value
    if isinstance(value, (bool, int, float)):
        return value
    if isinstance(value, dict):
        out = {}
        for key, item in value.items():
            normalized = str(key).lower().replace("_", "").replace("-", "")
            if (
                normalized in PII_KEYS
                or normalized.endswith(("name", "email", "phone", "address", "url"))
            ):
                continue
            sanitized = redact(item, depth + 1)
            if sanitized is not None:
                out[key] = sanitized
        return out or None
    if isinstance(value, (list, tuple, set)):
        out = [redact(item, depth + 1) for item in value]
        return [item for item in out if item is not None] or None
    return None


def _object(value):
    redacted = redact(value)
    if isinstance(redacted, dict):
        return redacted
    if redacted is None:
        return {}
    return {"value": redacted}


def _traceparent():
    return f"00-{secrets.token_hex(16)}-{secrets.token_hex(8)}-01"


def chain_hash(previous, entry, sequence, at, after_state):
    canonical = json.dumps(after_state, sort_keys=True, separators=(",", ":"))
    material = "|".join(
        [
            previous,
            entry.actor_id,
            entry.action,
            entry.entity_id,
            str(sequence),
            at.astimezone(UTC).isoformat(),
            canonical,
        ]
    )
    return hashlib.sha256(material.encode("utf-8")).hexdigest()


def build(entry, event_id, sequence, previous_hash, current_hash, after_state):
    data = {
        "actor_id": entry.actor_id,
        "actor_role": "SERVICE",
        "ip_address": "",
        "action": entry.action,
        "entity_type": entry.entity_type,
        "entity_id": entry.entity_id,
        "before_state": {},
        "after_state": after_state,
        "outcome": entry.outcome,
        "sequence": sequence,
        "prev_entity_hash": previous_hash,
        "current_entity_hash": current_hash,
    }
    if entry.change_reason:
        data["change_reason"] = entry.change_reason
    if entry.request_id:
        data["requestId"] = entry.request_id
    return {
        "specversion": "1.0",
        "id": event_id,
        "source": SOURCE,
        "type": EVENT_TYPE,
        "subject": f"entity:{entry.entity_type.lower()}:{entry.entity_id}",
        "time": (entry.occurred_at or datetime.now(UTC)).astimezone(UTC).isoformat(),
        "datacontenttype": "application/json",
        "traceparent": _traceparent(),
        "data": data,
    }


def record(conn, entry):
    """Appends one audit event using the caller's connection/transaction."""
    at = (entry.occurred_at or datetime.now(UTC)).astimezone(UTC)
    previous = conn.execute(
        """SELECT payload FROM audit_outbox WHERE aggregate_id=%s
           ORDER BY created_at DESC, id DESC LIMIT 1""",
        (entry.entity_id,),
    ).fetchone()
    previous_hash, sequence = ZERO_HASH, 1
    if previous:
        payload = previous["payload"] if isinstance(previous, dict) else previous[0]
        if isinstance(payload, str):
            payload = json.loads(payload)
        data = (payload or {}).get("data") or {}
        if data.get("current_entity_hash"):
            previous_hash = data["current_entity_hash"]
            sequence = int(data.get("sequence") or 0) + 1
    after_state = _object(entry.details)
    current_hash = chain_hash(previous_hash, entry, sequence, at, after_state)
    event_id = str(uuid4())
    event = build(entry, event_id, sequence, previous_hash, current_hash, after_state)
    conn.execute(
        """INSERT INTO audit_outbox
           (id, aggregate_type, aggregate_id, event_type, topic, partition_key, payload, created_at)
           VALUES (%s, 'AUDIT', %s, %s, %s, %s, %s, %s)""",
        (
            event_id,
            entry.entity_id,
            EVENT_TYPE,
            TOPIC,
            entry.entity_id,
            json.dumps(event, separators=(",", ":")),
            at,
        ),
    )
