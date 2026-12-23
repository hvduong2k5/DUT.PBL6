# Auditor guide — Audit ledger

One page for auditors who use `/admin/audit` in the employee web app. The
workspace is read-only: no screen can change or delete an audit record.

## Access

- An active employee account with `AUDIT_VIEW` granted at **GLOBAL** scope.
  A grant scoped to one warehouse does not open the ledger (403).
- The `ADMIN_AUDIT_ENABLED` feature flag must be on for your deployment; when
  it is off the page answers 404.
- A normal SSO session. The BFF needs the HttpOnly `oma_access_token` cookie to
  call the internal read API. If your session is opaque (Identity-BFF only),
  the page shows `AUDIT_AUTH_UNAVAILABLE`; sign in again through SSO.
- Your access is itself audited. Do not share screenshots containing personal
  data outside the investigation.

## Finding events

`/admin/audit` lists events newest first with time, actor, action, entity,
outcome, source and request id. Filters are written to the URL, so a link can
be shared with another auditor who holds the same grant:

| Filter | Meaning |
| --- | --- |
| `from` / `to` | Time range on `occurred_at` (inclusive). |
| `actor` | Acting principal id, for example `staff:<uuid>`. |
| `action` | Audited action name, for example `AssignTask`. |
| `outcome` | `SUCCESS`, `DENIED` or `FAILED`. |
| `entityType` / `entityId` | Business entity touched by the event. |
| `source` | Producing service or system. |
| `requestId` | Correlation id shared with the service logs. |
| `offset` | Pagination; 25 events per page. |

An empty table only means no event matches the filters. It is not proof that
nothing happened: widen the time range or remove filters first.

## Reading one event

Open a row to see `/admin/audit/{eventId}`:

- actor, actor role, action, outcome, source, request id and sequence;
- the entity and its subject;
- `before` and `after` JSON snapshots and the change reason;
- the previous and current entity hash.

`sequence` and the two hashes belong to one entity's hash chain. Sequence 1
starts from 64 zeros; every later event must carry the previous event's
current hash as its `prev` hash. The chain is per entity, not global.

"Toàn bộ lịch sử đối tượng" filters the list to that entity so you can read
the chain in order.

## Checking integrity

On the detail page press **Kiểm tra chuỗi**. The BFF asks PostgreSQL to run
`audit.integrity(entity_type, entity_id)`; the browser never computes a hash.

- **OK** means the stored chain is internally consistent for that entity.
- **Broken at sequence N** shows the expected and the actual previous hash.
  Treat it as a tamper or ingestion incident: do not edit rows, preserve the
  database snapshot and the displayed values, and escalate to the security
  and compliance owner (see `RUNBOOK.md`, section 6).

A broken chain can also follow a lost or replayed Kafka event, so include the
dead-letter topic and the producer's chain in the investigation.

## Limits and errors

- Responses are bounded and projected: `raw_event`, IP addresses beyond the
  detail field and unknown columns are not shown.
- No export and no bulk download in this version.
- `401` sign in again; `403` ask for a GLOBAL `AUDIT_VIEW` grant; `404` the
  event or page does not exist; `502` the read API returned something invalid;
  `503` the read API is down or the session has no access token. Retry after
  the dependency recovers; never retry a write, because there is no write.
