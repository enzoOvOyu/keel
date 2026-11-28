-- +goose Up
CREATE INDEX purge_connection_port_occupancy_port_id ON cmdb.connection_port_occupancy (tenant_id, port_id);
CREATE INDEX purge_network_interface_period_owner_asset_id ON cmdb.network_interface_period (tenant_id, owner_asset_id);
CREATE INDEX purge_network_interface_period_port_id ON cmdb.network_interface_period (tenant_id, port_id) WHERE port_id IS NOT NULL;
CREATE INDEX purge_physical_connection_physical_port_a_id ON cmdb.physical_connection (tenant_id, physical_port_a_id);
CREATE INDEX purge_physical_connection_physical_port_b_id ON cmdb.physical_connection (tenant_id, physical_port_b_id);

-- Traverse only FK parents discovered in the previous pass.
-- +goose StatementBegin
DO $$
DECLARE definition text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
  IF strpos(definition, $before1$  added bigint;$before1$)=0 THEN
    RAISE EXCEPTION 'Unexpected project purge definition (1)';
  END IF;
  definition := replace(definition, $before1$  added bigint;$before1$, $after1$  added bigint;
  walk_depth integer := 0;$after1$);
  IF strpos(definition, $before2$  CREATE TEMP TABLE purge_rows(rel oid, row_ref tid, PRIMARY KEY(rel,row_ref))$before2$)=0 THEN
    RAISE EXCEPTION 'Unexpected project purge definition (2)';
  END IF;
  definition := replace(definition, $before2$  CREATE TEMP TABLE purge_rows(rel oid, row_ref tid, PRIMARY KEY(rel,row_ref))$before2$, $after2$  CREATE TEMP TABLE purge_rows(rel oid, row_ref tid, depth integer NOT NULL DEFAULT 0, PRIMARY KEY(rel,row_ref))$after2$);
  IF strpos(definition, $before3$  LOOP
    added := 0;
    FOR item IN SELECT f.* FROM purge_fk f JOIN purge_rel r ON r.rel=f.child WHERE r.selector IS NULL AND EXISTS(SELECT 1 FROM purge_rows x WHERE x.rel=f.parent) LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,t.ctid FROM %s t JOIN %s p ON %s JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=p.ctid ON CONFLICT DO NOTHING',
        item.child,item.child::regclass,item.parent::regclass,item.predicate,item.parent);
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    -- Physical identities also depend on their typed owner records.
    FOR item IN SELECT unnest(ARRAY[
      'cmdb.asset'::regclass,'cmdb.hardware_component'::regclass,'cmdb.hardware_slot'::regclass,
      'cmdb.termination_point'::regclass,'cmdb.physical_connection'::regclass,'cmdb.mig_resource'::regclass
    ]) AS rel LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,c.ctid FROM cmdb.ci c JOIN %s t USING(tenant_id,ci_id)
        JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=t.ctid
        WHERE NOT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment a WHERE a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id AND a.project_id<>$1)
        ON CONFLICT DO NOTHING','cmdb.ci'::regclass::oid,item.rel,item.rel::oid) USING p_project;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    EXIT WHEN added=0;
  END LOOP;$before3$)=0 THEN
    RAISE EXCEPTION 'Unexpected project purge definition (3)';
  END IF;
  definition := replace(definition, $before3$  LOOP
    added := 0;
    FOR item IN SELECT f.* FROM purge_fk f JOIN purge_rel r ON r.rel=f.child WHERE r.selector IS NULL AND EXISTS(SELECT 1 FROM purge_rows x WHERE x.rel=f.parent) LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,t.ctid FROM %s t JOIN %s p ON %s JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=p.ctid ON CONFLICT DO NOTHING',
        item.child,item.child::regclass,item.parent::regclass,item.predicate,item.parent);
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    -- Physical identities also depend on their typed owner records.
    FOR item IN SELECT unnest(ARRAY[
      'cmdb.asset'::regclass,'cmdb.hardware_component'::regclass,'cmdb.hardware_slot'::regclass,
      'cmdb.termination_point'::regclass,'cmdb.physical_connection'::regclass,'cmdb.mig_resource'::regclass
    ]) AS rel LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,c.ctid FROM cmdb.ci c JOIN %s t USING(tenant_id,ci_id)
        JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=t.ctid
        WHERE NOT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment a WHERE a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id AND a.project_id<>$1)
        ON CONFLICT DO NOTHING','cmdb.ci'::regclass::oid,item.rel,item.rel::oid) USING p_project;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    EXIT WHEN added=0;
  END LOOP;$before3$, $after3$  LOOP
    ANALYZE purge_rows;
    added := 0;
    FOR item IN SELECT f.* FROM purge_fk f JOIN purge_rel r ON r.rel=f.child WHERE r.selector IS NULL AND EXISTS(SELECT 1 FROM purge_rows x WHERE x.rel=f.parent AND x.depth=walk_depth) LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,t.ctid,$1+1 FROM %s t JOIN %s p ON %s JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=p.ctid AND x.depth=$1 ON CONFLICT DO NOTHING',
        item.child,item.child::regclass,item.parent::regclass,item.predicate,item.parent) USING walk_depth;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    -- Physical identities also depend on their typed owner records.
    FOR item IN SELECT unnest(ARRAY[
      'cmdb.asset'::regclass,'cmdb.hardware_component'::regclass,'cmdb.hardware_slot'::regclass,
      'cmdb.termination_point'::regclass,'cmdb.physical_connection'::regclass,'cmdb.mig_resource'::regclass
    ]) AS rel LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,c.ctid,$2+1 FROM cmdb.ci c JOIN %s t USING(tenant_id,ci_id)
        JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=t.ctid AND x.depth=$2
        WHERE NOT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment a WHERE a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id AND a.project_id<>$1)
        ON CONFLICT DO NOTHING','cmdb.ci'::regclass::oid,item.rel,item.rel::oid) USING p_project,walk_depth;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    EXIT WHEN added=0;
    walk_depth := walk_depth+1;
  END LOOP;$after3$);
  IF strpos(definition, $before4$  DELETE FROM project.project WHERE project_id=p_project;$before4$)=0 THEN
    RAISE EXCEPTION 'Unexpected project purge definition (4)';
  END IF;
  definition := replace(definition, $before4$  DELETE FROM project.project WHERE project_id=p_project;$before4$, $after4$  DELETE FROM project.project WHERE project_id=p_project;
  -- Project-local credentials have distinct ownership scopes from global service keys.
  DELETE FROM platform.secret_record
  WHERE (purpose='fabric_ztp_ssh' AND scope='project' AND owner=p_project::text)
     OR (purpose='flows_script_ssh' AND scope=p_project::text)
     OR (purpose='provision_bmc_password' AND
       (scope='tenant/'||p_tenant||'/project/'||p_project
        OR scope LIKE 'tenant/'||p_tenant||'/project/'||p_project||'/deployment/%'));$after4$);
  EXECUTE definition;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE definition text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
  IF strpos(definition, $before1$  DELETE FROM project.project WHERE project_id=p_project;
  -- Project-local credentials have distinct ownership scopes from global service keys.
  DELETE FROM platform.secret_record
  WHERE (purpose='fabric_ztp_ssh' AND scope='project' AND owner=p_project::text)
     OR (purpose='flows_script_ssh' AND scope=p_project::text)
     OR (purpose='provision_bmc_password' AND
       (scope='tenant/'||p_tenant||'/project/'||p_project
        OR scope LIKE 'tenant/'||p_tenant||'/project/'||p_project||'/deployment/%'));$before1$)=0 THEN
    RAISE EXCEPTION 'Unexpected project purge definition (1)';
  END IF;
  definition := replace(definition, $before1$  DELETE FROM project.project WHERE project_id=p_project;
  -- Project-local credentials have distinct ownership scopes from global service keys.
  DELETE FROM platform.secret_record
  WHERE (purpose='fabric_ztp_ssh' AND scope='project' AND owner=p_project::text)
     OR (purpose='flows_script_ssh' AND scope=p_project::text)
     OR (purpose='provision_bmc_password' AND
       (scope='tenant/'||p_tenant||'/project/'||p_project
        OR scope LIKE 'tenant/'||p_tenant||'/project/'||p_project||'/deployment/%'));$before1$, $after1$  DELETE FROM project.project WHERE project_id=p_project;$after1$);
  IF strpos(definition, $before2$  LOOP
    ANALYZE purge_rows;
    added := 0;
    FOR item IN SELECT f.* FROM purge_fk f JOIN purge_rel r ON r.rel=f.child WHERE r.selector IS NULL AND EXISTS(SELECT 1 FROM purge_rows x WHERE x.rel=f.parent AND x.depth=walk_depth) LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,t.ctid,$1+1 FROM %s t JOIN %s p ON %s JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=p.ctid AND x.depth=$1 ON CONFLICT DO NOTHING',
        item.child,item.child::regclass,item.parent::regclass,item.predicate,item.parent) USING walk_depth;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    -- Physical identities also depend on their typed owner records.
    FOR item IN SELECT unnest(ARRAY[
      'cmdb.asset'::regclass,'cmdb.hardware_component'::regclass,'cmdb.hardware_slot'::regclass,
      'cmdb.termination_point'::regclass,'cmdb.physical_connection'::regclass,'cmdb.mig_resource'::regclass
    ]) AS rel LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,c.ctid,$2+1 FROM cmdb.ci c JOIN %s t USING(tenant_id,ci_id)
        JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=t.ctid AND x.depth=$2
        WHERE NOT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment a WHERE a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id AND a.project_id<>$1)
        ON CONFLICT DO NOTHING','cmdb.ci'::regclass::oid,item.rel,item.rel::oid) USING p_project,walk_depth;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    EXIT WHEN added=0;
    walk_depth := walk_depth+1;
  END LOOP;$before2$)=0 THEN
    RAISE EXCEPTION 'Unexpected project purge definition (2)';
  END IF;
  definition := replace(definition, $before2$  LOOP
    ANALYZE purge_rows;
    added := 0;
    FOR item IN SELECT f.* FROM purge_fk f JOIN purge_rel r ON r.rel=f.child WHERE r.selector IS NULL AND EXISTS(SELECT 1 FROM purge_rows x WHERE x.rel=f.parent AND x.depth=walk_depth) LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,t.ctid,$1+1 FROM %s t JOIN %s p ON %s JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=p.ctid AND x.depth=$1 ON CONFLICT DO NOTHING',
        item.child,item.child::regclass,item.parent::regclass,item.predicate,item.parent) USING walk_depth;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    -- Physical identities also depend on their typed owner records.
    FOR item IN SELECT unnest(ARRAY[
      'cmdb.asset'::regclass,'cmdb.hardware_component'::regclass,'cmdb.hardware_slot'::regclass,
      'cmdb.termination_point'::regclass,'cmdb.physical_connection'::regclass,'cmdb.mig_resource'::regclass
    ]) AS rel LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,c.ctid,$2+1 FROM cmdb.ci c JOIN %s t USING(tenant_id,ci_id)
        JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=t.ctid AND x.depth=$2
        WHERE NOT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment a WHERE a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id AND a.project_id<>$1)
        ON CONFLICT DO NOTHING','cmdb.ci'::regclass::oid,item.rel,item.rel::oid) USING p_project,walk_depth;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    EXIT WHEN added=0;
    walk_depth := walk_depth+1;
  END LOOP;$before2$, $after2$  LOOP
    added := 0;
    FOR item IN SELECT f.* FROM purge_fk f JOIN purge_rel r ON r.rel=f.child WHERE r.selector IS NULL AND EXISTS(SELECT 1 FROM purge_rows x WHERE x.rel=f.parent) LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,t.ctid FROM %s t JOIN %s p ON %s JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=p.ctid ON CONFLICT DO NOTHING',
        item.child,item.child::regclass,item.parent::regclass,item.predicate,item.parent);
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    -- Physical identities also depend on their typed owner records.
    FOR item IN SELECT unnest(ARRAY[
      'cmdb.asset'::regclass,'cmdb.hardware_component'::regclass,'cmdb.hardware_slot'::regclass,
      'cmdb.termination_point'::regclass,'cmdb.physical_connection'::regclass,'cmdb.mig_resource'::regclass
    ]) AS rel LOOP
      EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,c.ctid FROM cmdb.ci c JOIN %s t USING(tenant_id,ci_id)
        JOIN purge_rows x ON x.rel=%L::oid AND x.row_ref=t.ctid
        WHERE NOT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment a WHERE a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id AND a.project_id<>$1)
        ON CONFLICT DO NOTHING','cmdb.ci'::regclass::oid,item.rel,item.rel::oid) USING p_project;
      GET DIAGNOSTICS changed=ROW_COUNT;
      added := added+changed;
    END LOOP;
    EXIT WHEN added=0;
  END LOOP;$after2$);
  IF strpos(definition, $before3$  CREATE TEMP TABLE purge_rows(rel oid, row_ref tid, depth integer NOT NULL DEFAULT 0, PRIMARY KEY(rel,row_ref))$before3$)=0 THEN
    RAISE EXCEPTION 'Unexpected project purge definition (3)';
  END IF;
  definition := replace(definition, $before3$  CREATE TEMP TABLE purge_rows(rel oid, row_ref tid, depth integer NOT NULL DEFAULT 0, PRIMARY KEY(rel,row_ref))$before3$, $after3$  CREATE TEMP TABLE purge_rows(rel oid, row_ref tid, PRIMARY KEY(rel,row_ref))$after3$);
  IF strpos(definition, $before4$  added bigint;
  walk_depth integer := 0;$before4$)=0 THEN
    RAISE EXCEPTION 'Unexpected project purge definition (4)';
  END IF;
  definition := replace(definition, $before4$  added bigint;
  walk_depth integer := 0;$before4$, $after4$  added bigint;$after4$);
  EXECUTE definition;
END $$;
-- +goose StatementEnd
DROP INDEX cmdb.purge_physical_connection_physical_port_b_id;
DROP INDEX cmdb.purge_physical_connection_physical_port_a_id;
DROP INDEX cmdb.purge_network_interface_period_port_id;
DROP INDEX cmdb.purge_network_interface_period_owner_asset_id;
DROP INDEX cmdb.purge_connection_port_occupancy_port_id;
