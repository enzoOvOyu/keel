-- +goose Up
ALTER TABLE provision.implementation_plan ADD COLUMN effective_nodes jsonb, ADD COLUMN source_revisions jsonb;

-- +goose Down
ALTER TABLE provision.implementation_plan DROP COLUMN effective_nodes, DROP COLUMN source_revisions;
