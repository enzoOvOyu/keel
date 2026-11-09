-- +goose Up
ALTER TABLE platform.secret_record ADD CONSTRAINT secret_record_identity UNIQUE (purpose,scope,owner);
-- +goose Down
ALTER TABLE platform.secret_record DROP CONSTRAINT secret_record_identity;
