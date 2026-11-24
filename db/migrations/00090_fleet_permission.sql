-- +goose Up
UPDATE iam.permission SET scope='project' WHERE code='fleet.read';
INSERT INTO iam.role_permission(role_id,permission_code)
SELECT role_id,'fleet.read' FROM iam.role
WHERE protected AND scope IN('project','deployment') AND name IN('DL','OPS','Observer')
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM iam.role_permission WHERE permission_code='fleet.read';
UPDATE iam.permission SET scope='reserved' WHERE code='fleet.read';
