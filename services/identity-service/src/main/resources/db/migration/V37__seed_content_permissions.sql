-- Editorial content permissions are explicit IAM grants, never realm-role
-- bypasses. Content-service authorizes each action from the signed
-- permission_grants claim and only accepts GLOBAL scope in this version.
INSERT INTO iam_permissions (permission_code, resource_code, action_code, risk_level, scope_required, description)
VALUES
    ('CONTENT_ARTICLE_VIEW', 'CONTENT_ARTICLE', 'VIEW', 'LOW', TRUE, 'Read editorial articles and revision history with GLOBAL scope'),
    ('CONTENT_ARTICLE_CREATE', 'CONTENT_ARTICLE', 'CREATE', 'MEDIUM', TRUE, 'Create an editorial article with GLOBAL scope'),
    ('CONTENT_ARTICLE_EDIT', 'CONTENT_ARTICLE', 'EDIT', 'MEDIUM', TRUE, 'Edit an article and reserve a new slug with GLOBAL scope'),
    ('CONTENT_ARTICLE_SUBMIT', 'CONTENT_ARTICLE', 'SUBMIT', 'MEDIUM', TRUE, 'Submit a revision for review with GLOBAL scope'),
    ('CONTENT_ARTICLE_APPROVE', 'CONTENT_ARTICLE', 'APPROVE', 'HIGH', TRUE, 'Approve a pending revision with GLOBAL scope'),
    ('CONTENT_ARTICLE_REJECT', 'CONTENT_ARTICLE', 'REJECT', 'HIGH', TRUE, 'Reject a pending revision with a reason and GLOBAL scope'),
    ('CONTENT_ARTICLE_PUBLISH', 'CONTENT_ARTICLE', 'PUBLISH', 'HIGH', TRUE, 'Publish or restore a visible article with GLOBAL scope'),
    ('CONTENT_ARTICLE_HIDE', 'CONTENT_ARTICLE', 'HIDE', 'HIGH', TRUE, 'Hide a published article with GLOBAL scope')
ON CONFLICT (permission_code) DO NOTHING;

-- Editorial roles separate authoring, approval and publication duties.
-- Role-code uniqueness is a PARTIAL unique index (V9, then V13:
-- uq_iam_roles_role_code_unarchived on (role_code) WHERE archived_at IS NULL),
-- so ON CONFLICT (role_code) cannot infer it (SQLSTATE 42P10). Seed with a
-- NOT EXISTS guard instead, which is idempotent under any constraint shape.
INSERT INTO iam_roles (role_id, role_code, role_name, description, is_protected, is_enabled)
SELECT seed.role_id::uuid, seed.role_code, seed.role_name, seed.description, seed.is_protected, seed.is_enabled
FROM (VALUES
    ('c0000000-0000-0000-0000-000000000001', 'CONTENT_EDITOR', 'Biên tập nội dung', 'Tạo, chỉnh sửa và gửi duyệt bài viết', FALSE, TRUE),
    ('c0000000-0000-0000-0000-000000000002', 'CONTENT_APPROVER', 'Duyệt nội dung', 'Phê duyệt hoặc từ chối bài viết chờ duyệt', FALSE, TRUE),
    ('c0000000-0000-0000-0000-000000000003', 'CONTENT_PUBLISHER', 'Xuất bản nội dung', 'Xuất bản, ẩn hoặc phục hồi bài viết đã duyệt', FALSE, TRUE)
) AS seed(role_id, role_code, role_name, description, is_protected, is_enabled)
WHERE NOT EXISTS (
    SELECT 1 FROM iam_roles existing
    WHERE existing.role_code = seed.role_code AND existing.archived_at IS NULL
);

INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
JOIN iam_permissions p ON p.permission_code IN (
    'CONTENT_ARTICLE_VIEW', 'CONTENT_ARTICLE_CREATE', 'CONTENT_ARTICLE_EDIT', 'CONTENT_ARTICLE_SUBMIT'
)
WHERE r.role_code = 'CONTENT_EDITOR' AND r.is_enabled = TRUE AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;

INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
JOIN iam_permissions p ON p.permission_code IN (
    'CONTENT_ARTICLE_VIEW', 'CONTENT_ARTICLE_APPROVE', 'CONTENT_ARTICLE_REJECT'
)
WHERE r.role_code = 'CONTENT_APPROVER' AND r.is_enabled = TRUE AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;

INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
JOIN iam_permissions p ON p.permission_code IN (
    'CONTENT_ARTICLE_VIEW', 'CONTENT_ARTICLE_PUBLISH', 'CONTENT_ARTICLE_HIDE'
)
WHERE r.role_code = 'CONTENT_PUBLISHER' AND r.is_enabled = TRUE AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- ADMIN is a role bundle too: it receives the grants but never bypasses them.
INSERT INTO iam_role_permissions (role_id, permission_code)
SELECT r.role_id, p.permission_code
FROM iam_roles r
JOIN iam_permissions p ON p.permission_code LIKE 'CONTENT_ARTICLE_%'
WHERE r.role_code = 'ADMIN' AND r.is_enabled = TRUE AND r.archived_at IS NULL
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- After deploying, sync affected principals through PermissionSyncService
-- (forceRelogin=false for additive grants) and refresh tokens. SQL seed data
-- cannot rewrite already-issued JWTs or Keycloak permission attributes.
