-- +goose Up
INSERT INTO iam.role_permission (role_id, permission_code)
SELECT role_id, 'fabric.configure'
FROM iam.role
WHERE protected AND scope = 'project' AND name = 'DL'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM iam.role_permission
WHERE permission_code = 'fabric.configure'
  AND role_id IN (
    SELECT role_id FROM iam.role
    WHERE protected AND scope = 'project' AND name = 'DL'
  );
