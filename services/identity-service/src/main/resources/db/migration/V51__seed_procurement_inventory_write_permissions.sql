-- V51: Seed the procurement receiving and inventory write permissions that
-- backend/BFF authorization already checks but that were missing from the
-- identity catalogue, so no principal -- SUPER_ADMIN included, since it
-- resolves the catalogue at sync time (V48) -- could ever hold them.
--
-- PROCUREMENT_RECEIVE and PROCUREMENT_VARIANCE_RESOLVE are checked by the
-- procurement backend and the identity procurement facade
-- (AdminProcurementApiProxyController). They were first seeded by V31; they
-- are re-asserted here idempotently so a catalogue or ADMIN grant row that
-- is missing in a deployed database is repaired instead of staying absent.
-- INVENTORY_ISSUE_CREATE and INVENTORY_ADJUSTMENT_CREATE are checked by the
-- web BFF inventory handler (issue-create / adjustment-create) alongside the
-- existing INVENTORY_RECEIPT_CREATE (V12), and were never seeded. They follow
-- that row's pattern: resource INVENTORY, action ISSUE_CREATE /
-- ADJUSTMENT_CREATE, HIGH risk, scope required (assigned warehouse or
-- GLOBAL). No B2B_* codes are seeded: there is no backend behind them yet.
--
-- Bare ON CONFLICT DO NOTHING covers both the permission_code primary key
-- and uq_iam_permission_resource_action UNIQUE (resource_code, action_code),
-- so re-running against a database that already holds any of these rows is
-- a no-op rather than a unique-violation abort.
INSERT INTO iam_permissions (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES
    ('PROCUREMENT_RECEIVE', 'PROCUREMENT', 'RECEIVE', 'HIGH', TRUE,
     'Create, read and inspect goods receipts in the assigned warehouse or GLOBAL scope.'),
    ('PROCUREMENT_VARIANCE_RESOLVE', 'PROCUREMENT', 'VARIANCE_RESOLVE', 'HIGH', TRUE,
     'Resolve receipt variances in the assigned warehouse or GLOBAL scope.'),
    ('INVENTORY_ISSUE_CREATE', 'INVENTORY', 'ISSUE_CREATE', 'HIGH', TRUE,
     'Create inventory issue documents within the assigned warehouse or GLOBAL scope.'),
    ('INVENTORY_ADJUSTMENT_CREATE', 'INVENTORY', 'ADJUSTMENT_CREATE', 'HIGH', TRUE,
     'Create inventory adjustment documents within the assigned warehouse or GLOBAL scope.')
ON CONFLICT DO NOTHING;

-- Grant to the existing enabled ADMIN role only (a0000000-0000-0000-0000-
-- 000000000001, seeded by V7), following the V31/V50 grant pattern. No
-- warehouse or procurement role is seeded in this catalogue, so there is
-- no other role to grant; assign these permissions to such roles through
-- role administration if they are created later. SUPER_ADMIN resolves the
-- whole catalogue at sync time (V48), so it needs no grant row here. Do not
-- create principals or reactivate roles.
INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
JOIN iam_permissions p ON p.permission_code IN (
    'PROCUREMENT_RECEIVE',
    'PROCUREMENT_VARIANCE_RESOLVE',
    'INVENTORY_ISSUE_CREATE',
    'INVENTORY_ADJUSTMENT_CREATE'
)
WHERE r.role_code = 'ADMIN' AND r.is_enabled = TRUE AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- After deploying, sync affected principals through PermissionSyncService
-- (forceRelogin=false for additive grants) and refresh tokens. SQL seed data
-- cannot rewrite already-issued JWTs or Keycloak permission attributes.
