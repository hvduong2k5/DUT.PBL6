-- V29 is Care Ticket; V23/V24, V27 and V28 are allocated on peer branches.
-- Additive only. Sync affected ADMIN principals with PermissionSync and refresh
-- sessions after migration. No accounts, roles or assignments are created.
INSERT INTO iam_permissions (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES
 ('RETURN_CASE_VIEW','CARE_RETURN_CASE','VIEW','MEDIUM',true,'Read global Care return review context including decision ceilings; no private file access'),
 ('RETURN_CASE_REVIEW','CARE_RETURN_CASE','REVIEW','MEDIUM',true,'Start return review and request customer information'),
 ('RETURN_CASE_DECIDE','CARE_RETURN_CASE','DECIDE','HIGH',true,'Record a versioned return decision; does not execute a refund'),
 ('RETURN_CASE_REFUND_WITHOUT_RETURN','CARE_RETURN_CASE','WAIVE_RETURN','CRITICAL',true,'Explicit exception to approve without returned goods; not granted by default')
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code FROM iam_roles r
JOIN iam_permissions p ON p.permission_code IN
 ('RETURN_CASE_VIEW','RETURN_CASE_REVIEW','RETURN_CASE_DECIDE')
WHERE r.role_code='ADMIN' AND r.is_enabled=true AND r.archived_at IS NULL
ON CONFLICT DO NOTHING;

-- RETURN_CASE_REFUND_WITHOUT_RETURN is deliberately NOT granted, even to ADMIN.
-- Grant only through an explicitly approved IAM role policy, then PermissionSync.
