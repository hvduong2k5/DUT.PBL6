-- V47: Seed the EMPLOYEE_ACCOUNT_VIEW permission.
--
-- V7 was already applied in deployed databases, so the permission must NOT
-- be added by editing V7: that changes its Flyway checksum and fails
-- validation on startup (applied -966965660 vs resolved -433257870 after
-- PR #284). New changes to applied history always ship as a new migration.
--
-- scope_required = TRUE: the effective grant scope comes from the role
-- assignment (iam_role_assignments). Holders of a GLOBAL assignment, such
-- as the bootstrap ADMIN principal (V21), receive EMPLOYEE_ACCOUNT_VIEW#GLOBAL
-- after the next permission sync to Keycloak and token refresh.
INSERT INTO iam_permissions
    (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES
    ('EMPLOYEE_ACCOUNT_VIEW', 'EMPLOYEE', 'VIEW', 'MEDIUM', TRUE,
     'Xem hồ sơ và danh sách nhân sự')
ON CONFLICT (permission_code) DO UPDATE
SET resource_code = EXCLUDED.resource_code,
    action_code = EXCLUDED.action_code,
    risk_level = EXCLUDED.risk_level,
    scope_required = EXCLUDED.scope_required,
    description = EXCLUDED.description;

-- Grant the permission to the supreme ADMIN role (same pattern as V8/V21).
-- ADMIN is not a bypass: access still requires this explicit
-- iam_role_permissions row and an effective assignment scope.
INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT 'a0000000-0000-0000-0000-000000000001', permission_code
FROM iam_permissions
WHERE permission_code = 'EMPLOYEE_ACCOUNT_VIEW'
ON CONFLICT (role_id, permission_code) DO NOTHING;
