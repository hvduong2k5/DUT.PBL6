-- Audit read permission for the Auditor group.
-- Scope is required: a WAREHOUSE grant must never be treated as a global
-- audit view. Do not attach it to any role here; access is assigned through
-- role management.
INSERT INTO iam_permissions
    (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES
    ('AUDIT_VIEW', 'AUDIT', 'VIEW', 'HIGH', TRUE,
     'Read the audit ledger and verify hash-chain integrity within the assigned scope')
ON CONFLICT (permission_code) DO NOTHING;
