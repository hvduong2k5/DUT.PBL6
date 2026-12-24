INSERT INTO iam_permissions(permission_code,resource_code,action_code,risk_level,scope_required,description)
VALUES
 ('REVIEW_VIEW','PRODUCT_REVIEW','VIEW','LOW',true,'Read verified product reviews'),
 ('REVIEW_REPLY','PRODUCT_REVIEW','REPLY','MEDIUM',true,'Publish a store reply'),
 ('REVIEW_MODERATE','PRODUCT_REVIEW','MODERATE','MEDIUM',true,'Hide or restore reviewed content'),
 ('REVIEW_PHOTO_MODERATE','PRODUCT_REVIEW','PHOTO_MODERATE','MEDIUM',true,'Moderate individual review images')
ON CONFLICT(permission_code) DO NOTHING;

INSERT INTO iam_role_permissions(role_id,permission_code)
SELECT r.role_id,p.permission_code FROM iam_roles r JOIN iam_permissions p
ON p.permission_code IN ('REVIEW_VIEW','REVIEW_REPLY','REVIEW_MODERATE','REVIEW_PHOTO_MODERATE')
WHERE r.role_code='ADMIN' AND r.is_enabled AND r.archived_at IS NULL
ON CONFLICT DO NOTHING;
