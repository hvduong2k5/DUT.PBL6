# Audit Service Runbook

Audit Plane (MS-18) for `audit_db`. The service is configuration-only:

- **Writer:** Redpanda Connect consumes `audit.events.v1` and calls
  `audit.append_event(jsonb)`.
- **Reader:** PostgREST exposes the `audit` schema internally (never public)
  with the `audit_reader` effective role.
- **Storage:** PostgreSQL `audit_db` with append-only ledger tables.

## 0. Producer wiring (why the ledger can be empty)

Every business service writes `vn.omama.audit.record.v1` to its own
transactional outbox and relays it to `audit.events.v1`; the sink above is
the only writer into `audit_db`. An empty ledger with a working read API
means no producer relay reached the broker, or the sink is not consuming.
Check, in order: broker reachable from producers, each producer's broker
env below, sink consumer lag (section 1), then DLQ (section 2).

| Service | Broker env | Relay starts when |
| --- | --- | --- |
| identity, catalog | `KAFKA_BOOTSTRAP_SERVERS` | always (outbox publisher) |
| care, profile, procurement, inventory, content, order | `KAFKA_BROKERS` | brokers set (empty = rows stay in outbox) |
| promotion | `PROMOTION_KAFKA_BROKERS` or `KAFKA_BROKERS` | brokers set; audit publishing no longer needs `PROMOTION_ORDER_EVENTS_ENABLED` |
| shipping | `SHIPPING_KAFKA_BROKERS` | always (defaults `localhost:9092`) |
| fulfillment | `FULFILLMENT_KAFKA_BROKERS` | brokers set |
| marketing | `MARKETING_KAFKA_BROKERS` + `MARKETING_AUDIT_RELAY_ENABLED=true` | both set |
| media | `KAFKA_BROKERS` | always (defaults `localhost:9092`) |
| analytics | `KAFKA_BROKERS` | relay thread runs inside the `api` process |
| ai-agent | `KAFKA_BROKERS` | outbox rows written; relay deployment must be verified |
| traceability | `KAFKA_BROKERS` + `OUTBOX_RELAY_ENABLED=true` | both set |
| notification | `NOTIFICATION_KAFKA_BROKERS` or `KAFKA_BROKERS` | brokers set |

Defaults pointing at `localhost:9092`/`kafka:9092` do not resolve on the
deployment network: set the broker env to the real broker alias on every
producer, and confirm the audit sink and PostgREST resources are running.

## 1. Health and consumer lag

Signals:

- Redpanda Connect metrics: `redpanda_lag` and `input_pending` (labels
  `topic`, `partition`), plus `redpanda_nacks` for rejected records.
- Kafka consumer group lag:
  `rpk group describe audit-service-writer` (or `kafka-consumer-groups.sh
  --describe --group audit-service-writer`).
- PostgREST readiness and a `GET /rpc/integrity` smoke call.

Thresholds:

| Level | Lag | Action |
| --- | --- | --- |
| Warning | > 10,000 messages or > 5 minutes | Check connector logs and DB latency; scale replicas up to the partition count. |
| Critical | > 100,000 messages or > 30 minutes | Page on-call; check `audit_db` disk, locks and Redpanda broker health. |

A growing `redpanda_nacks` means messages are being dead-lettered; go to
section 2. Never reset the consumer group offsets forward while lag is high.

## 2. Dead-letter queue (`audit.events.dlq.v1`)

Invalid or failed messages are routed to `audit.events.dlq.v1` instead of
being dropped. The fallback output keeps the original payload and adds
`fallback_error` metadata.

Triage:

1. Inspect without committing:
   `rpk topic consume audit.events.dlq.v1 --offset start --num 20`.
2. Classify:
   - **Schema violation** (`audit sink: ... required`): fix or upgrade the
     producer; the event cannot be appended as-is.
   - **Hash/sequence mismatch** (`audit hash chain mismatch`,
     `audit sequence mismatch`): a preceding event is missing or out of
     order. Replay the preceding events in partition order before this one.
   - **Database error**: restore database availability, then replay.
3. Preserve the message. Do not delete DLQ records until the root cause is
   captured in the incident ticket.

Note: when `append_event` raises, the `chain_conflicts` INSERT from the same
statement is rolled back with it. The durable conflict evidence is the DLQ
record plus the incident ticket; `chain_conflicts` is populated by operational
triage/replay tooling that inserts conflicts from DLQ messages.

## 3. Replay and rebuild

Replay is idempotent per `event_id`: `append_event` returns early when the
event is already stored.

Replay DLQ messages:

1. Verify the root cause is fixed.
2. Produce the DLQ payload back to `audit.events.v1` preserving the original
   Kafka key (entity id), so the partition order is kept:
   `rpk topic produce audit.events.v1 --key <entity_id> --file <payload.json>`.
3. Watch lag and the DLQ count until they return to zero.

Rebuild `audit_entries`:

1. Stop the connector (scale to zero) so the consumer group does not advance.
2. Create a fresh database, apply `migrations/001`, `002`, `003`.
3. Reset the consumer group to the earliest offset:
   `rpk group seek audit-service-writer --to start` (or delete the group).
4. Start the connector. `hash_chain_segments` is rebuilt automatically in
   first-seen order; replay must be in Kafka partition order.
5. Compare row counts and run `audit.integrity(entity_type, entity_id)` for
   sampled entities before switching PostgREST to the rebuilt database.
6. Keep the old database as evidence until sign-off.

Do not rebuild by UPDATE/DELETE: the append-only triggers reject it by design.

## 4. JWKS rotation

PostgREST verifies Keycloak tokens with `PGRST_JWT_SECRET`, which must contain
the Keycloak JWKS JSON fetched from `$AUDIT_OIDC_JWKS_URL` at deploy time.

1. Fetch the current JWKS from the issuer URL stored in
   `$AUDIT_OIDC_JWKS_URL` (never hardcode the domain).
2. Update `PGRST_JWT_SECRET` in the Coolify resource (JSON, single line).
3. Restart the PostgREST resource.
4. Verify: a valid Auditor token returns 200 on `/audit_entries`; a token
   without `pg_role` gets 401/403; an expired token gets 401.

## 5. Retention

- Legal minimum: at least 1 year for audit evidence (architecture requirement).
- `audit_entries` and `chain_conflicts` are append-only. Retention is applied
  by archiving/dropping whole partitions (future partitioning) after compliance
  approval, never by row DELETE.
- `hash_chain_segments` must not be pruned independently of the entries it
  points at, otherwise later events look like chain breaks.
- Backups: `audit_db` must be backed up with the same retention as the audit
  evidence, and restores must be integrity-checked with `audit.integrity`.

## 6. Integrity alarm

If `audit.integrity` returns `{ok:false,...}`:

1. Treat it as a tamper/incident signal; do not modify rows.
2. Preserve the database snapshot and the returned
   `brokenAtSequence`/`expectedPrevHash`/`actualPrevHash`.
3. Identify the entity and the first broken sequence; compare with the DLQ and
   the producer's local chain.
4. Restore the affected data from a verified backup or rebuild from Kafka
   (section 3), then re-run `audit.integrity`.
5. Escalate to the security/compliance owner.

## 7. Web Audit workspace rollout

The `/admin/audit` workspace and its BFF are gated by `AUDIT_VIEW#GLOBAL`
only (no feature flag). Roll out in this order:

1. **Prerequisites**
   - `audit_db` is migrated (001/002/003) and the PostgREST read API answers a
     signed `GET /audit_entries` smoke call.
   - The Keycloak mapper sets `pg_role=audit_reader` for the Auditor group.
   - `AUDIT_VIEW` exists in Identity and an Auditor test account has a
     **GLOBAL** grant. A WAREHOUSE grant must return 403 on the page.
   - The Web BFF reaches the audit read API through the internal gateway route
     (`API_GATEWAY_UPSTREAM_URL` + `/audit`, see `sync-audit-routes.sh`) and the
     session can expose the HttpOnly `oma_access_token` cookie (OIDC mode).
     Identity-BFF opaque sessions get `503 AUDIT_AUTH_UNAVAILABLE` by design.
2. **Configure** the Web resource in Coolify:
   - `API_GATEWAY_UPSTREAM_URL=<gateway root, e.g. http://api-gateway:8000/api/v1>`
3. **Deploy** the web app and verify:
   - an Auditor with GLOBAL scope sees "Nhật ký kiểm toán" and can load
     `/admin/audit`, open an event and run "Kiểm tra chuỗi";
   - an employee without the grant does not see the navigation item and gets
     the no-permission state;
   - a WAREHOUSE-scoped Auditor gets 403;
   - the browser never sends its own Authorization header: the BFF forwards
     only the trusted cookie.
4. **Monitor** the BFF 502/503 rates and the integrity alarm (section 6).
5. **Rollback**: revoke the `AUDIT_VIEW` grant (or disable the Kong route). The
   read API and the ledger are unchanged.

