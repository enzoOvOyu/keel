-- +goose Up
ALTER TABLE fabric.configuration_changeset ADD COLUMN configuration_domains text[] NOT NULL DEFAULT '{}';
ALTER TABLE fabric.configuration_target ADD COLUMN module_issues jsonb NOT NULL DEFAULT '[]'::jsonb;
-- +goose Down
ALTER TABLE fabric.configuration_target DROP COLUMN module_issues;
ALTER TABLE fabric.configuration_changeset DROP COLUMN configuration_domains;
