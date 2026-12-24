-- V48: Seed the protected SUPER_ADMIN role with every current permission.
--
-- SUPER_ADMIN is separate from ADMIN: ADMIN keeps its explicit grants and
-- remains subject to per-permission checks. A principal only receives the
-- full catalogue when assigned SUPER_ADMIN with an ACTIVE, in-window GLOBAL
-- assignment; PermissionSyncService resolves the catalogue at sync time, so
-- permissions added by later migrations are included without another grant
-- migration. Existing tokens do not change: sync the principal to Keycloak
-- and refresh the session after assignment.
INSERT INTO iam_roles (role_id, role_code, role_name, description, is_protected, is_enabled)
VALUES (
    'a0000000-0000-0000-0000-000000000003',
    'SUPER_ADMIN',
    'Quản trị viên tối cao',
    'Toàn bộ permission trong danh mục IAM với phạm vi GLOBAL',
    TRUE,
    TRUE
)
ON CONFLICT (role_id) DO UPDATE
SET role_name = EXCLUDED.role_name,
    description = EXCLUDED.description,
    is_protected = TRUE,
    is_enabled = TRUE;

UPDATE iam_roles
SET is_protected = TRUE,
    is_enabled = TRUE
WHERE role_code = 'SUPER_ADMIN'
  AND archived_at IS NULL;

INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
CROSS JOIN iam_permissions p
WHERE r.role_code = 'SUPER_ADMIN'
  AND r.is_enabled = TRUE
  AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;
