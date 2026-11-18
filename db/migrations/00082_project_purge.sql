-- +goose Up
INSERT INTO iam.permission(code,scope) VALUES('platform.projects.delete','platform');
INSERT INTO iam.role_permission(role_id,permission_code)
SELECT role_id,'platform.projects.delete' FROM iam.role WHERE protected AND scope='platform' AND name='Platform Admin';

-- +goose StatementBegin
CREATE FUNCTION project.purge_project(p_project uuid)
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  p_tenant uuid;
  item record;
  guard_name text;
  guards text[];
  changed bigint;
  added bigint;
  resources jsonb;
BEGIN
  SELECT tenant_id INTO STRICT p_tenant FROM project.project WHERE project_id=p_project FOR UPDATE;
  -- These rows are project roots or exclusively owned descendants. Shared catalog,
  -- policy, account and audit tables are not followed by the FK traversal.
  CREATE TEMP TABLE purge_rel(rel oid PRIMARY KEY, selector text) ON COMMIT DROP;
  INSERT INTO purge_rel SELECT name::regclass, 'project_id=$1' FROM unnest(ARRAY[
    'project.member','project.deployment','iam.role_binding','platform.ai_usage',
    'cmdb.project_ci_assignment','cmdb.observation_producer','cmdb.ip_address_domain','cmdb.revision',
    'kickoff.source_document','kickoff.import_job','kickoff.import_file','kickoff.job',
    'kickoff.mapping_profile','kickoff.project_mode','kickoff.preparation_task','kickoff.scenario_topology',
    'kickoff.scenario_network','kickoff.scenario_release',
    'fabric.background_task','fabric.config_profile_revision','fabric.configuration_changeset',
    'fabric.delivery','fabric.device_progress_record','fabric.implementation_task','fabric.workspace',
    'fabric.ztp_batch','fabric.ztp_profile_revision','flows.binding','flows.execution',
    'flows.file_provenance','flows.script_batch','flows.workbench_command'
  ]) name;
  INSERT INTO purge_rel VALUES
    ('cmdb.pending_asset_access'::regclass,'authorization_project_id=$1'),
    ('cmdb.revision_member'::regclass,'revision_id IN(SELECT revision_id FROM cmdb.revision WHERE project_id=$1)'),
    ('cmdb.revision_network_member'::regclass,'revision_id IN(SELECT revision_id FROM cmdb.revision WHERE project_id=$1)'),
    ('cmdb.ci'::regclass,'ci_id IN(SELECT ci_id FROM pg_temp.purge_owned_ci)');

  INSERT INTO purge_rel SELECT name::regclass, NULL FROM unnest(ARRAY[
    'cmdb.asset','cmdb.asset_retirement','cmdb.asset_version','cmdb.cable_period',
    'cmdb.ci_change_event','cmdb.component_installation','cmdb.component_realization',
    'cmdb.component_realization_period','cmdb.connection_period','cmdb.connection_port_occupancy',
    'cmdb.expected_component','cmdb.expected_interface','cmdb.expected_port','cmdb.expected_slot',
    'cmdb.external_ref','cmdb.fact_observation','cmdb.hardware_component','cmdb.hardware_component_period',
    'cmdb.hardware_relation','cmdb.hardware_relation_period','cmdb.hardware_slot','cmdb.identity_candidate',
    'cmdb.identity_decision','cmdb.ip_prefix','cmdb.mig_configuration_period','cmdb.mig_generation',
    'cmdb.mig_resource','cmdb.mig_resource_period','cmdb.mig_review','cmdb.model_binding',
    'cmdb.model_binding_period','cmdb.network_adjacency_period','cmdb.network_baseline_period',
    'cmdb.network_bfd_profile_configuration','cmdb.network_bgp_peer_configuration',
    'cmdb.network_interface_period','cmdb.network_interface_state_period','cmdb.network_port_configuration_period',
    'cmdb.network_port_period','cmdb.network_roce_buffer_pool','cmdb.network_roce_configuration_period',
    'cmdb.network_roce_traffic_mapping','cmdb.network_routing_configuration_period','cmdb.network_software_period',
    'cmdb.observation_batch','cmdb.observation_source_conflict','cmdb.physical_connection',
    'cmdb.rack_placement','cmdb.rack_placement_period','cmdb.relation_review','cmdb.termination_point',
    'kickoff.candidate','kickoff.change_set','kickoff.chunk_run','kickoff.consumer_receipt',
    'kickoff.engineering_checkpoint','kickoff.evidence','kickoff.interactive_plan',
    'kickoff.interactive_proposal_version','kickoff.mapping_revision','kickoff.parsed_artifact',
    'kickoff.planning_input_version','kickoff.planning_record','kickoff.planning_resource_file',
    'kickoff.planning_run','kickoff.review_decision','kickoff.review_task','kickoff.review_task_item',
    'kickoff.scenario_network_check','kickoff.scenario_network_version','kickoff.scenario_topology_check',
    'kickoff.scenario_topology_issue','kickoff.scenario_topology_version','kickoff.section','kickoff.skill_invocation','kickoff.stage_run',
    'fabric.config_profile_publication','fabric.configuration_command_revision','fabric.configuration_command_target',
    'fabric.configuration_dry_run','fabric.configuration_target','fabric.device_preparation',
    'fabric.engineering_dispatch','fabric.input_snapshot','fabric.plan_import','fabric.plan_revision',
    'fabric.task_batch','fabric.task_target','fabric.ztp_environment','fabric.ztp_event','fabric.ztp_target'
  ]) name;

  CREATE TEMP TABLE purge_owned_ci ON COMMIT DROP AS
    WITH RECURSIVE shared(ci_id) AS (
      SELECT ci_id FROM cmdb.project_ci_assignment WHERE tenant_id=p_tenant AND project_id<>p_project
      UNION
      SELECT a.parent_asset_id FROM cmdb.asset a JOIN shared s ON s.ci_id=a.ci_id
       WHERE a.tenant_id=p_tenant AND a.parent_asset_id IS NOT NULL
    ), candidates AS (
      SELECT ci_id FROM cmdb.project_ci_assignment WHERE project_id=p_project
      UNION SELECT ci_id FROM cmdb.pending_asset_access WHERE authorization_project_id=p_project
    )
    SELECT c.ci_id FROM candidates c
     WHERE NOT EXISTS(SELECT 1 FROM shared s WHERE s.ci_id=c.ci_id)
       AND NOT EXISTS(
         SELECT 1 FROM cmdb.revision_member m JOIN cmdb.revision r USING(tenant_id,revision_id)
          WHERE m.tenant_id=p_tenant AND m.assets_ref=c.ci_id AND r.project_id<>p_project);
  CREATE UNIQUE INDEX ON purge_owned_ci(ci_id);

  -- Break the two nullable Kickoff back pointers before ordering the FK graph.
  UPDATE kickoff.candidate SET decision_id=NULL WHERE decision_id IS NOT NULL AND import_id IN(SELECT import_id FROM kickoff.import_job WHERE project_id=p_project);
  UPDATE kickoff.chunk_run SET change_set_id=NULL WHERE change_set_id IS NOT NULL AND import_id IN(SELECT import_id FROM kickoff.import_job WHERE project_id=p_project);

  CREATE TEMP TABLE purge_rows(rel oid, row_ref tid, PRIMARY KEY(rel,row_ref)) ON COMMIT DROP;
  FOR item IN SELECT * FROM purge_rel WHERE selector IS NOT NULL LOOP
    EXECUTE format('INSERT INTO purge_rows SELECT %L::oid,t.ctid FROM %s t WHERE %s',
      item.rel,item.rel::regclass,item.selector) USING p_project;
  END LOOP;

  CREATE TEMP TABLE purge_fk ON COMMIT DROP AS
  SELECT c.conrelid child,c.confrelid parent,
    (SELECT string_agg(format('t.%I=p.%I', a.attname,b.attname),' AND ' ORDER BY k.n)
     FROM unnest(c.conkey,c.confkey) WITH ORDINALITY k(aid,bid,n)
     JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=k.aid
     JOIN pg_attribute b ON b.attrelid=c.confrelid AND b.attnum=k.bid) predicate
  FROM pg_constraint c JOIN purge_rel child ON child.rel=c.conrelid JOIN purge_rel parent ON parent.rel=c.confrelid
  WHERE c.contype='f'
    AND NOT (c.conrelid='kickoff.candidate'::regclass AND c.confrelid='kickoff.review_decision'::regclass)
    AND NOT (c.conrelid='kickoff.chunk_run'::regclass AND c.confrelid='kickoff.change_set'::regclass);

  LOOP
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
  END LOOP;

  DELETE FROM kickoff.command_receipt r WHERE r.tenant_id=p_tenant AND r.resource_id IN(
    SELECT p_project UNION SELECT import_id FROM kickoff.import_job WHERE project_id=p_project
    UNION SELECT job_id FROM kickoff.job WHERE project_id=p_project
    UNION SELECT release_id FROM kickoff.scenario_release WHERE project_id=p_project
    UNION SELECT source_document_id FROM kickoff.source_document WHERE project_id=p_project
    UNION SELECT task_id FROM kickoff.review_task JOIN purge_rows x ON x.rel='kickoff.review_task'::regclass AND x.row_ref=kickoff.review_task.ctid
    UNION SELECT plan_id FROM kickoff.interactive_plan JOIN purge_rows x ON x.rel='kickoff.interactive_plan'::regclass AND x.row_ref=kickoff.interactive_plan.ctid
  );
  DELETE FROM cmdb.command_receipt r WHERE r.tenant_id=p_tenant AND (
    (r.response->>'project_id'=p_project::text OR r.response#>>'{scope,project_id}'=p_project::text) OR EXISTS(
      SELECT 1 FROM cmdb.ci c JOIN purge_rows x ON x.rel='cmdb.ci'::regclass AND x.row_ref=c.ctid WHERE c.ci_id=r.resource_id));
  UPDATE iam.session SET project_id=NULL,deployment_id=NULL,context_revision=context_revision+1
  WHERE project_id=p_project OR deployment_id IN(SELECT deployment_id FROM project.deployment WHERE project_id=p_project);

  SELECT jsonb_build_object(
    'objects', coalesce((SELECT jsonb_agg(DISTINCT object_key) FROM (
      SELECT object_key FROM kickoff.source_document WHERE project_id=p_project
      UNION ALL SELECT a.object_key FROM kickoff.parsed_artifact a JOIN purge_rows x ON x.rel='kickoff.parsed_artifact'::regclass AND x.row_ref=a.ctid
      UNION ALL SELECT a.parsed_object_key FROM kickoff.planning_resource_file a JOIN purge_rows x ON x.rel='kickoff.planning_resource_file'::regclass AND x.row_ref=a.ctid
      UNION ALL SELECT a.source_key FROM fabric.plan_import a JOIN purge_rows x ON x.rel='fabric.plan_import'::regclass AND x.row_ref=a.ctid
      UNION ALL SELECT a.rows_key FROM fabric.plan_import a JOIN purge_rows x ON x.rel='fabric.plan_import'::regclass AND x.row_ref=a.ctid
    ) storage WHERE object_key IS NOT NULL AND object_key<>''),'[]'::jsonb),
    'workspaces',coalesce((SELECT jsonb_agg(workspace_id) FROM fabric.workspace WHERE project_id=p_project),'[]'::jsonb),
     'batches',coalesce((SELECT jsonb_agg(batch_id) FROM fabric.ztp_batch WHERE project_id=p_project),'[]'::jsonb),
    'boot_files',coalesce((SELECT jsonb_agg(jsonb_build_object('batch_id',b.batch_id,'asset_id',t.asset_id,'nonce',t.token_nonce,'sha256',p.sha256))
      FROM fabric.ztp_batch b JOIN fabric.ztp_profile_revision p ON p.profile_id=b.profile_id AND p.revision=b.profile_revision
      JOIN fabric.ztp_target t USING(batch_id)
      WHERE b.project_id=p_project AND b.environment->>'boot_transport'='tftp'),'[]'::jsonb)
  ) INTO resources;

  -- Catalog revisions are tenant assets. Only the administrative origin link is removed.
  IF EXISTS(SELECT 1 FROM cmdb.model_revision WHERE origin_project_id=p_project) THEN
    ALTER TABLE cmdb.model_revision DISABLE TRIGGER model_revision_immutable;
    UPDATE cmdb.model_revision SET origin_project_id=NULL WHERE origin_project_id=p_project;
    ALTER TABLE cmdb.model_revision ENABLE TRIGGER model_revision_immutable;
  END IF;

  SET CONSTRAINTS ALL IMMEDIATE;
  CREATE TEMP TABLE purge_remaining ON COMMIT DROP AS SELECT DISTINCT rel FROM purge_rows;
  LOOP
    SELECT r.rel INTO item FROM purge_remaining r WHERE NOT EXISTS(
      SELECT 1 FROM purge_fk f JOIN purge_remaining c ON c.rel=f.child WHERE f.parent=r.rel AND f.child<>r.rel
    ) ORDER BY r.rel LIMIT 1;
    IF NOT FOUND THEN
      IF EXISTS(SELECT 1 FROM purge_remaining) THEN
        RAISE EXCEPTION 'cycle in project purge dependencies';
      END IF;
      EXIT;
    END IF;
    -- Inline triggers protect normal business history. Bypass those deletion
    -- guards only for this transaction and keep PostgreSQL FK triggers active.
    SELECT array_agg(tgname::text) INTO guards FROM pg_trigger
    WHERE tgrelid=item.rel AND NOT tgisinternal AND (tgtype & 8)<>0 AND tgenabled='O';
    FOREACH guard_name IN ARRAY coalesce(guards,ARRAY[]::text[]) LOOP
      EXECUTE format('ALTER TABLE %s DISABLE TRIGGER %I',item.rel::regclass,guard_name);
    END LOOP;
    EXECUTE format('DELETE FROM %s t USING purge_rows x WHERE x.rel=$1 AND x.row_ref=t.ctid',item.rel::regclass) USING item.rel;
    FOREACH guard_name IN ARRAY coalesce(guards,ARRAY[]::text[]) LOOP
      EXECUTE format('ALTER TABLE %s ENABLE TRIGGER %I',item.rel::regclass,guard_name);
    END LOOP;
    DELETE FROM purge_remaining WHERE rel=item.rel;
  END LOOP;
  DELETE FROM project.project WHERE project_id=p_project;
  RETURN resources;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION project.purge_project(uuid);
DELETE FROM iam.role_permission WHERE permission_code='platform.projects.delete';
DELETE FROM iam.permission WHERE code='platform.projects.delete';
