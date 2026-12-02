-- Additive: V30 owns Care Return review grants. Historical migrations are immutable.
-- Run PermissionSync for affected ADMIN principals and refresh staff sessions.
INSERT INTO iam_permissions (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES ('RETURN_EVIDENCE_VIEW','CARE_RETURN_EVIDENCE','VIEW','HIGH',true,
        'Open clean evidence bound to a Care return case; also requires RETURN_CASE_VIEW in GLOBAL scope')
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code FROM iam_roles r
JOIN iam_permissions p ON p.permission_code='RETURN_EVIDENCE_VIEW'
WHERE r.role_code='ADMIN' AND r.is_enabled=true AND r.archived_at IS NULL
ON CONFLICT DO NOTHING;
