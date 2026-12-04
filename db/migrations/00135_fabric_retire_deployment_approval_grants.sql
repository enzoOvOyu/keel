-- +goose Up
-- 原有实施角色沿用统一的配置权限，历史权限保留为不可再分配的兼容记录。
INSERT INTO iam.role_permission(role_id, permission_code)
SELECT role_id, 'fabric.configure' FROM iam.role_permission WHERE permission_code = 'fabric.deploy'
ON CONFLICT DO NOTHING;

UPDATE iam.permission SET scope = 'reserved' WHERE code IN ('fabric.deploy', 'fabric.approve');

-- +goose Down
UPDATE iam.permission SET scope = 'project' WHERE code IN ('fabric.deploy', 'fabric.approve');
