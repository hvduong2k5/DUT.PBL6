INSERT INTO iam_permissions (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES ('MARKETING_FINANCE_VIEW', 'MARKETING', 'FINANCE_VIEW', 'MEDIUM', FALSE, 'Read attributed payment amounts for campaigns')
ON CONFLICT (permission_code) DO NOTHING;
