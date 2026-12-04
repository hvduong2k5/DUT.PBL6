-- Additive catalogue only. V31-V33 belong to Care on this branch; recheck peers
-- before merge. No existing roles, assignments, accounts or permissions change.
-- Explicitly approve a warehouse-scoped role policy, then PermissionSync affected
-- employees and refresh sessions before enabling the private Inventory listener.
INSERT INTO iam_permissions (permission_code,resource_code,action_code,risk_level,scope_required,description)
VALUES
 ('RETURN_GOODS_VIEW','INVENTORY_RETURN_GOODS','VIEW','MEDIUM',true,'Read registered retail return scope and warehouse custody receipt; GLOBAL or matching WAREHOUSE scope'),
 ('RETURN_GOODS_RECEIVE','INVENTORY_RETURN_GOODS','RECEIVE','HIGH',true,'Record immutable physical receipt of retail returns at the configured warehouse; no inspection, stock or refund authority')
ON CONFLICT (permission_code) DO NOTHING;
-- Deliberately no automatic role grant, including ADMIN. Care review and legacy
-- stock-receipt grants do not imply physical return custody execution authority.
