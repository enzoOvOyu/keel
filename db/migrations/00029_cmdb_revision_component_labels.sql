-- +goose Up
-- 展示名也是快照内容；不把当前 CI 名称混入旧成员版本。
ALTER TABLE cmdb.revision_member ADD COLUMN display_name text;
-- +goose Down
ALTER TABLE cmdb.revision_member DROP COLUMN display_name;
