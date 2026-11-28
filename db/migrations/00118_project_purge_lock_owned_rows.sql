-- +goose Up
-- The temporary ownership graph stores CTIDs. Lock each owned row as it enters
-- the graph so concurrent Fabric, Provision and Kickoff workers cannot move it.
-- +goose StatementBegin
DO $$
DECLARE definition text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
  definition := replace(definition, 'FROM %s t WHERE %s'',', 'FROM %s t WHERE %s FOR UPDATE OF t'',');
  definition := replace(definition, 'x.depth=$1 ON CONFLICT DO NOTHING'',', 'x.depth=$1 FOR UPDATE OF t ON CONFLICT DO NOTHING'',');
  definition := replace(definition, 'ON CONFLICT DO NOTHING'',''cmdb.ci''::regclass::oid,item.rel,item.rel::oid)',
    'FOR UPDATE OF c ON CONFLICT DO NOTHING'',''cmdb.ci''::regclass::oid,item.rel,item.rel::oid)');
  EXECUTE definition;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE definition text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
  EXECUTE replace(replace(definition,' FOR UPDATE OF t',''), 'FOR UPDATE OF c ON CONFLICT DO NOTHING','ON CONFLICT DO NOTHING');
END $$;
-- +goose StatementEnd
