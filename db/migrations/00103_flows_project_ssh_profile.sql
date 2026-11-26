-- +goose Up
CREATE TABLE flows.project_ssh_profile (
  project_id uuid NOT NULL REFERENCES project.project(project_id) ON DELETE CASCADE,
  profile_id uuid PRIMARY KEY,
  name text NOT NULL,
  secret_ref uuid NOT NULL UNIQUE REFERENCES platform.secret_record,
  known_hosts text NOT NULL
);
CREATE INDEX project_ssh_profile_project ON flows.project_ssh_profile(project_id,name,profile_id);

-- +goose StatementBegin
CREATE FUNCTION flows.remove_project_ssh_key() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  DELETE FROM platform.secret_record WHERE secret_ref=OLD.secret_ref;
  RETURN OLD;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER remove_project_ssh_key AFTER DELETE ON flows.project_ssh_profile
FOR EACH ROW EXECUTE FUNCTION flows.remove_project_ssh_key();

-- +goose Down
DELETE FROM flows.project_ssh_profile;
DROP TABLE flows.project_ssh_profile;
DROP FUNCTION flows.remove_project_ssh_key();
