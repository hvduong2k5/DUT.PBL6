-- Additive catalogue only; no roles, accounts, assignments or existing grants.
-- Before activation: approved warehouse-specific assignments, PermissionSync
-- for affected employees and refresh their sessions. No GLOBAL write authority.
INSERT INTO iam_permissions (permission_code,resource_code,action_code,risk_level,scope_required,description)
VALUES
 ('RETURN_GOODS_DISPOSITION_VIEW','INVENTORY_RETURN_DISPOSAL','VIEW','MEDIUM',true,'Read latest return disposal plan and remaining custody; GLOBAL or matching WAREHOUSE'),
 ('RETURN_GOODS_DISPOSITION_PROPOSE','INVENTORY_RETURN_DISPOSAL','PROPOSE','HIGH',true,'Propose disposal at the exact WAREHOUSE; does not attest completion or change stock'),
 ('RETURN_GOODS_DISPOSITION_APPROVE','INVENTORY_RETURN_DISPOSAL','APPROVE','HIGH',true,'Approve or reject another employee disposal proposal at the exact WAREHOUSE; never physical completion')
ON CONFLICT (permission_code) DO NOTHING;
-- No implicit ADMIN, Care reviewer, receiver or batch-QC authority. Completion
-- permission/API is deliberately not introduced before atomic result/outbox work.
