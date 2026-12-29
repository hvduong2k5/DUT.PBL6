# Audit demo data

`seed-demo.sql` inserts 12 realistic events for four entities through
`audit.append_event(jsonb)`, so every per-entity hash chain is valid:

| Entity | Events |
| --- | --- |
| `FULFILLMENT_ORDER` / `ORDER-DEMO-1001` | create, assign, denied packing, failed shipping |
| `PRODUCT` / `SKU-DEMO-001` | create, price update, pause |
| `RETURN_CASE` / `RET-DEMO-7` | customer request, care approval, warehouse receipt |
| `PAYMENT` / `PAY-DEMO-9` | capture, denied refund |

The seed is re-runnable: fixed event ids plus an owner-only cleanup block.
It ends with assertions on the row count and on `audit.integrity` for all four
entities.

## Apply locally

```powershell
psql -v ON_ERROR_STOP=1 -d audit_db -f ../migrations/001_audit_schema.sql
psql -v ON_ERROR_STOP=1 -d audit_db `
  -v consumer_password='<throwaway>' `
  -v reader_password='<throwaway>' `
  -v authenticator_password='<throwaway>' `
  -f ../migrations/002_audit_roles.sql
psql -v ON_ERROR_STOP=1 -d audit_db -f ../migrations/003_audit_anon_role.sql
psql -v ON_ERROR_STOP=1 -d audit_db -f seed-demo.sql
```

Verify a chain directly in SQL (no browser hashing involved):

```powershell
psql -d audit_db -c "SELECT audit.integrity('FULFILLMENT_ORDER','ORDER-DEMO-1001')"
# {"ok": true}
```

## Read through PostgREST

Start the read API with `postgrest/postgrest` and the variables in
`../postgrest/postgrest.env.example`. The token must be a Keycloak access token
whose Auditor mapper sets `pg_role=audit_reader`; the anonymous role has no
privileges.

```bash
export AUDIT_READ_API=http://127.0.0.1:3000
export TOKEN='<auditor access token>'

# Newest events first
curl -s -H "Authorization: Bearer $TOKEN" \
  "$AUDIT_READ_API/audit_entries?limit=5" | jq

# One entity in chain order
curl -s -H "Authorization: Bearer $TOKEN" \
  "$AUDIT_READ_API/audit_entries?entity_type=eq.FULFILLMENT_ORDER&entity_id=eq.ORDER-DEMO-1001&order=sequence.asc" | jq

# Time range (PostgREST logic tree)
curl -s -H "Authorization: Bearer $TOKEN" \
  "$AUDIT_READ_API/audit_entries?and=(occurred_at.gte.2026-12-17T00:00:00Z,occurred_at.lte.2026-12-19T00:00:00Z)" | jq

# Verify the chain
curl -s -H "Authorization: Bearer $TOKEN" \
  "$AUDIT_READ_API/rpc/integrity?p_entity_type=FULFILLMENT_ORDER&p_entity_id=ORDER-DEMO-1001" | jq
# {"ok": true}

# Anonymous must be denied
curl -s -o /dev/null -w '%{http_code}\n' "$AUDIT_READ_API/audit_entries"
```

## CI E2E

The `audit` job in `.github/workflows/service-delivery.yml` applies the
migrations, runs the SQL tests, seeds this demo data, starts
`postgrest/postgrest:v16.8` against the migrated database with a TEST-ONLY
HS256 secret, generates a short-lived test JWT with
`../tests/make-test-jwt.mjs` (`pg_role=audit_reader`), asserts the ledger and
`/rpc/integrity` reads, and asserts that the `audit_anon` role is denied.
The secret is a throwaway CI value, not a production credential.
