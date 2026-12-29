-- V52: Seed the Web Admin permission vocabulary that was missing from the
-- identity catalogue, and repair the SUPER_ADMIN grant rows.
--
-- The Web Admin registry (ADMIN_PERMISSIONS in apps/web-user) already gates
-- screens on these 25 codes, but they were never seeded into iam_permissions,
-- so no principal -- SUPER_ADMIN included, since it resolves the catalogue at
-- sync time (V48) -- could ever hold them; the UI only worked through alias
-- expansion of older codes (USER_VIEW, CATALOG_VIEW, ...). Seeding them makes
-- the catalogue the single source of truth for the whole registry.
--
-- The SUPER_ADMIN grant rows are also re-asserted against the full current
-- catalogue: V48 only granted the catalogue as it existed when it was
-- applied, so role reads that count grant rows under-reported SUPER_ADMIN
-- (74 rows against a 127-code registry on the live database). Effective
-- permissions already resolved the whole catalogue; this keeps the stored
-- rows consistent with that.
--
-- Bare ON CONFLICT DO NOTHING covers both the permission_code primary key
-- and uq_iam_permission_resource_action UNIQUE (resource_code, action_code),
-- so a database that already holds any of these rows is a no-op.
INSERT INTO iam_permissions (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES
    ('ACCESS_REVIEW_VIEW', 'ACCESS_REVIEW', 'VIEW', 'MEDIUM', FALSE, 'Review employee access assignments and effective permissions'),
    ('ADMIN_DASHBOARD_VIEW', 'ADMIN_DASHBOARD', 'VIEW', 'LOW', FALSE, 'View the administration dashboard'),
    ('B2B_FILE_VIEW', 'B2B_FILE', 'VIEW', 'MEDIUM', TRUE, 'View files attached to B2B requests in the assigned scope'),
    ('B2B_ORDER_CONVERT', 'B2B_ORDER', 'CONVERT', 'HIGH', TRUE, 'Convert an accepted B2B quote into an order in the assigned scope'),
    ('B2B_QUOTE_DRAFT', 'B2B_QUOTE', 'DRAFT', 'MEDIUM', TRUE, 'Draft B2B quotes in the assigned scope'),
    ('B2B_QUOTE_ISSUE', 'B2B_QUOTE', 'ISSUE', 'HIGH', TRUE, 'Issue B2B quotes in the assigned scope'),
    ('B2B_QUOTE_REJECT', 'B2B_QUOTE', 'REJECT', 'MEDIUM', TRUE, 'Reject B2B quote requests in the assigned scope'),
    ('B2B_QUOTE_WITHDRAW', 'B2B_QUOTE', 'WITHDRAW', 'MEDIUM', TRUE, 'Withdraw issued B2B quotes in the assigned scope'),
    ('B2B_REQUEST_ASSIGN', 'B2B_REQUEST', 'ASSIGN', 'MEDIUM', TRUE, 'Assign B2B requests in the assigned scope'),
    ('B2B_REQUEST_INFO_REQUEST', 'B2B_REQUEST', 'INFO_REQUEST', 'MEDIUM', TRUE, 'Request more information on B2B requests in the assigned scope'),
    ('B2B_REQUEST_VIEW', 'B2B_REQUEST', 'VIEW', 'MEDIUM', TRUE, 'View B2B requests in the assigned scope'),
    ('DELIVERY_WORKBENCH_VIEW', 'DELIVERY_WORKBENCH', 'VIEW', 'MEDIUM', TRUE, 'View the delivery workbench in the assigned scope'),
    ('EMPLOYEE_ACCOUNT_CREATE', 'EMPLOYEE_ACCOUNT', 'CREATE', 'HIGH', FALSE, 'Create employee accounts'),
    ('EMPLOYEE_ACCOUNT_LOCK', 'EMPLOYEE_ACCOUNT', 'LOCK', 'HIGH', FALSE, 'Lock and unlock employee accounts'),
    ('EMPLOYEE_ACCOUNT_UPDATE', 'EMPLOYEE_ACCOUNT', 'UPDATE', 'HIGH', FALSE, 'Update employee account details'),
    ('PACKING_CHECKLIST_UPDATE', 'PACKING_CHECKLIST', 'UPDATE', 'MEDIUM', TRUE, 'Update packing checklists in the assigned scope'),
    ('PACKING_MANAGEMENT_VIEW', 'PACKING_MANAGEMENT', 'VIEW', 'MEDIUM', TRUE, 'View packing management in the assigned scope'),
    ('PACKING_TASK_COMPLETE', 'PACKING_TASK', 'COMPLETE', 'MEDIUM', TRUE, 'Complete packing tasks in the assigned scope'),
    ('PACKING_TASK_VIEW', 'PACKING_TASK', 'VIEW', 'LOW', TRUE, 'View packing tasks in the assigned scope'),
    ('PACKING_WORKBENCH_VIEW', 'PACKING_WORKBENCH', 'VIEW', 'MEDIUM', TRUE, 'View the packing workbench in the assigned scope'),
    ('PRODUCT_MANAGE', 'PRODUCT', 'MANAGE', 'HIGH', FALSE, 'Create and edit products in administration'),
    ('PRODUCT_VIEW', 'PRODUCT', 'VIEW', 'LOW', FALSE, 'View products in administration'),
    ('RETURN_FINANCIAL_VIEW', 'RETURN_FINANCIAL', 'VIEW', 'HIGH', TRUE, 'View financial details of returns in the assigned scope'),
    ('SHIPMENT_MANAGEMENT_VIEW', 'SHIPMENT_MANAGEMENT', 'VIEW', 'MEDIUM', TRUE, 'View shipment management in the assigned scope'),
    ('SHIPMENT_SENSITIVE_VIEW', 'SHIPMENT', 'SENSITIVE_VIEW', 'HIGH', TRUE, 'View sensitive shipment details in the assigned scope')
ON CONFLICT DO NOTHING;

INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
CROSS JOIN iam_permissions p
WHERE r.role_code = 'SUPER_ADMIN'
  AND r.is_enabled = TRUE
  AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- After deploying, sync SUPER_ADMIN principals through PermissionSyncService
-- (forceRelogin=false for additive grants) and refresh tokens. SQL seed data
-- cannot rewrite already-issued JWTs or Keycloak permission attributes.
