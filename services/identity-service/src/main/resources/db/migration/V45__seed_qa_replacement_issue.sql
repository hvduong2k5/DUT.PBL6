-- Permission catalogue only. Do not attach to any existing role.
INSERT INTO iam_permissions (permission_code,resource_code,action_code,risk_level,scope_required,description)
VALUES ('RETURN_REPLACEMENT_ISSUE','CARE_QA_REPLACEMENT','ISSUE','HIGH',true,
        'Pack and hand over dedicated QA replacement units for the exact warehouse')
ON CONFLICT (permission_code) DO NOTHING;
