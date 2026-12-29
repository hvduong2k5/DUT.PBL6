-- Customer profile administration read permission for the profile-service
-- staff surface (GET /api/v1/admin/customers[/{id}]).
-- Scope is required: only a GLOBAL grant opens the customer list, matching
-- the profile-service RequirePermission check.
INSERT INTO iam_permissions (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES
    ('CUSTOMER_PROFILE_VIEW', 'CUSTOMER_PROFILE', 'VIEW', 'HIGH', TRUE, 'Read customer profiles in administration with GLOBAL scope')
ON CONFLICT (permission_code) DO NOTHING;

-- Assign to the existing enabled ADMIN role only, like the promotion seed in
-- V32. SUPER_ADMIN resolves the whole catalogue at sync time (V48), so it
-- needs no grant row here. Do not create principals or reactivate roles.
INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
JOIN iam_permissions p ON p.permission_code = 'CUSTOMER_PROFILE_VIEW'
WHERE r.role_code = 'ADMIN' AND r.is_enabled = TRUE AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- After deploying, sync affected principals through PermissionSyncService
-- (forceRelogin=false for additive grants) and refresh tokens. SQL seed data
-- cannot rewrite already-issued JWTs or Keycloak permission attributes.
