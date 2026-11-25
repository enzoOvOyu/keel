-- +goose Up
ALTER TABLE fabric.delivery ADD COLUMN assurance jsonb NOT NULL DEFAULT '[]'::jsonb
 CHECK (jsonb_typeof(assurance) = 'array');

-- +goose Down
ALTER TABLE fabric.delivery DROP COLUMN assurance;
