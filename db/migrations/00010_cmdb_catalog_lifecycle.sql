-- +goose Up
CREATE TABLE cmdb.model_revision_transition (
 transition_id uuid PRIMARY KEY,
 model_revision_id uuid NOT NULL REFERENCES cmdb.model_revision,
 from_state text NOT NULL,to_state text NOT NULL,
 actor_id uuid NOT NULL REFERENCES iam.app_user,
 reason text NOT NULL DEFAULT '',recorded_at timestamptz NOT NULL DEFAULT now(),
 content_etag text NOT NULL
);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.protect_model_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND OLD.state='published' AND NEW.state='deprecated' AND
 (to_jsonb(OLD)-ARRAY['state','owner_scope'])=(to_jsonb(NEW)-ARRAY['state','owner_scope']) THEN RETURN NEW; END IF;
 IF OLD.state IN('published','deprecated') THEN RAISE EXCEPTION 'published model revision is immutable' USING ERRCODE='23514'; END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 IF NEW.model_id<>OLD.model_id OR NEW.variant_id<>OLD.variant_id OR NEW.catalog_scope<>OLD.catalog_scope OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id THEN
 RAISE EXCEPTION 'model revision identity is immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER model_transition_immutable BEFORE UPDATE OR DELETE ON cmdb.model_revision_transition FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();

-- +goose Down
-- Greenfield schema rollback is not a data cutback workflow.
DROP TABLE cmdb.model_revision_transition;
