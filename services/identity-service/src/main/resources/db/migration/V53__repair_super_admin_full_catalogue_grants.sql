-- V53: Seed the SUPER_ADMIN grant rows missing from the live catalogue.
-- Live catalogue holds 152 permissions while SUPER_ADMIN grant rows covered
-- 139, so role/session counts under-reported SUPER_ADMIN by 13. Effective
-- permissions already resolve the whole catalogue (V48); this re-asserts the
-- stored rows against every current iam_permissions code, whatever seeded it.
INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
CROSS JOIN iam_permissions p
WHERE r.role_code = 'SUPER_ADMIN'
  AND r.is_enabled = TRUE
  AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;
