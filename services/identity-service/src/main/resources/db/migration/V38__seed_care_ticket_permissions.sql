-- V23/V24 Shipping, V27 Promotion and V28 Procurement are allocated on peer branches.
-- Additive only. After migration run PermissionSync for affected ADMIN principals,
-- then refresh employee sessions. No accounts, roles or assignments are created.
INSERT INTO iam_permissions (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES
 ('TICKET_QUEUE_VIEW','SUPPORT_TICKET','QUEUE_VIEW','LOW',true,'Read the global support ticket queue'),
 ('TICKET_CONVERSATION_VIEW','SUPPORT_TICKET','CONVERSATION_VIEW','MEDIUM',true,'Read customer-visible ticket conversations'),
 ('TICKET_INTERNAL_NOTE_VIEW','SUPPORT_TICKET','INTERNAL_NOTE_VIEW','MEDIUM',true,'Read private ticket notes'),
 ('TICKET_CONTEXT_VIEW','SUPPORT_TICKET','CONTEXT_VIEW','MEDIUM',true,'Read ticket order references'),
 ('TICKET_CLAIM','SUPPORT_TICKET','CLAIM','MEDIUM',true,'Claim an unassigned ticket for self'),
 ('TICKET_NOTE_WRITE','SUPPORT_TICKET','NOTE_WRITE','MEDIUM',true,'Write an internal ticket note'),
 ('TICKET_REPLY','SUPPORT_TICKET','REPLY','MEDIUM',true,'Reply in-app to an assigned ticket'),
 ('TICKET_TRANSITION','SUPPORT_TICKET','TRANSITION','MEDIUM',true,'Transition an assigned ticket')
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code FROM iam_roles r
JOIN iam_permissions p ON p.permission_code IN
 ('TICKET_QUEUE_VIEW','TICKET_CONVERSATION_VIEW','TICKET_INTERNAL_NOTE_VIEW','TICKET_CONTEXT_VIEW',
  'TICKET_CLAIM','TICKET_NOTE_WRITE','TICKET_REPLY','TICKET_TRANSITION')
WHERE r.role_code='ADMIN' AND r.is_enabled=true AND r.archived_at IS NULL
ON CONFLICT DO NOTHING;
