-- V49: Ensure ADMIN holds every user-management permission.
--
-- V7 granted the original user/role/permission set to ADMIN and V47 added
-- EMPLOYEE_ACCOUNT_VIEW, but later catalogue additions are seeded per
-- migration and can be missed. This idempotent grant covers the whole
-- user-management resource family so ADMIN can always administer accounts,
-- employees, roles and permissions. SUPER_ADMIN is unaffected: it resolves
-- the full catalogue at permission-sync time. Existing tokens do not change:
-- sync affected principals to Keycloak and refresh sessions after deploy.
INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT 'a0000000-0000-0000-0000-000000000001', permission_code
FROM iam_permissions
WHERE resource_code IN (
    'USER',
    'EMPLOYEE',
    'EMPLOYEE_PROFILE',
    'EMPLOYEE_COMPLIANCE',
    'INVITATION',
    'ROLE',
    'ROLE_ASSIGNMENT',
    'ROLE_PERMISSION'
)
OR permission_code IN (
    'USER_VIEW',
    'USER_STATUS_MANAGE',
    'USER_PASSWORD_RESET',
    'USER_SESSION_REVOKE',
    'EMPLOYEE_INVITE',
    'EMPLOYEE_INVITATION_REVOKE',
    'EMPLOYEE_ACCOUNT_VIEW',
    'ROLE_VIEW',
    'ROLE_MANAGE',
    'ROLE_ASSIGN',
    'PERMISSION_VIEW',
    'PERMISSION_MANAGE'
)
ON CONFLICT (role_id, permission_code) DO NOTHING;
