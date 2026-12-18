-- Additive catalogue only. V31-V34 belong to Care on this branch; recheck peers
-- before merge/deploy. No roles, accounts, assignments or existing grants change.
-- After an approved GLOBAL/WAREHOUSE role policy: PermissionSync affected staff
-- and refresh employee sessions before enabling native examination APIs.
INSERT INTO iam_permissions (permission_code,resource_code,action_code,risk_level,scope_required,description)
VALUES
 ('RETURN_GOODS_INSPECTION_VIEW','INVENTORY_RETURN_EXAMINATION','VIEW','MEDIUM',true,'Read registered retail return scope, retained custody and factual examination; GLOBAL or matching WAREHOUSE scope'),
 ('RETURN_GOODS_INSPECT','INVENTORY_RETURN_EXAMINATION','INSPECT','HIGH',true,'Record one immutable factual examination at the configured warehouse; pending disposition/quarantine only, never stock or refund authority')
ON CONFLICT (permission_code) DO NOTHING;
-- No implicit ADMIN grant. Receiving, legacy QC and Care review permissions
-- do not confer either of these dedicated inspection grants.
