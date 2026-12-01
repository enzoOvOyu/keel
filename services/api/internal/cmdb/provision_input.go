package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

const provisionAssetJoin = `JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
 LEFT JOIN cmdb.revision_member bm ON bm.tenant_id=rm.tenant_id AND bm.revision_id=rm.revision_id AND bm.section='bindings' AND bm.object_id=rm.object_id
 LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=bm.tenant_id AND mb.period_id=bm.bindings_ref
 LEFT JOIN cmdb.model_revision model ON model.model_revision_id=mb.model_revision_id
 LEFT JOIN cmdb.product_model product ON product.model_id=model.model_id`

const provisionAssetJSON = `to_jsonb(v)||jsonb_build_object('asset_id',v.ci_id,'source_details',v.attributes->'reviewed_import',
 'device_role',` + capturedDeviceRole + `,'model_revision_id',mb.model_revision_id,'manufacturer_id',product.manufacturer_id,'model_name',product.model_name,
 'primary_serial',(SELECT CASE WHEN count(DISTINCT x.normalized_value)=1 THEN min(x.raw_value) END
 FROM cmdb.revision_member er JOIN cmdb.external_ref x ON x.tenant_id=er.tenant_id AND x.external_ref_id=er.external_refs_ref
 WHERE er.tenant_id=rm.tenant_id AND er.revision_id=rm.revision_id AND er.section='external_refs' AND er.object_id=rm.object_id AND x.identifier_type='serial_number'))`

func (s *Service) ProvisionPlanningTargetIDs(ctx context.Context, tx pgx.Tx, actor iam.Principal, revision uuid.UUID) ([]uuid.UUID, error) {
	if _, err := s.revisionAccess(importContext(ctx, &actor), tx, revision, false); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT rm.object_id FROM cmdb.revision_member rm WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets'`+provisionTargetScope+` ORDER BY rm.object_id`, actor.TenantID, revision)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// ProvisionTargets validates selected assets before Kickoff publishes a Release.
func (s *Service) ProvisionTargets(ctx context.Context, actor iam.Principal, revision uuid.UUID, ids []uuid.UUID) ([]c.CmdbAsset, error) {
	r := importContext(ctx, &actor)
	if _, err := s.revisionAccess(r, s.IAM.Pool, revision, false); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT `+provisionAssetJSON+`||`+provisionExpectationJSON+` FROM cmdb.revision_member rm `+provisionAssetJoin+provisionExpectationJoins+`
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND rm.object_id=ANY($3) AND rm.object_id NOT IN (`+fabricSnapshotSpareIDs+`)
 AND v.asset_type IN ('server','management_server','storage','storage_appliance','compute_tray') ORDER BY rm.object_id`, actor.TenantID, revision, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []c.CmdbAsset{}
	for rows.Next() {
		var raw []byte
		var asset c.CmdbAsset
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &asset); err != nil {
			return nil, err
		}
		out = append(out, asset)
	}
	return out, rows.Err()
}

// 两个固定版本须包含同一端接。Fabric 发布可以只选交换机，装机目标按
// Provision 的稳定 CI 单独匹配，不要求服务器也出现在交换机发布清单中。
func (s *Service) ProvisionBootPaths(ctx context.Context, actor iam.Principal, revision, networkRevision uuid.UUID, targets, switches []uuid.UUID) ([]ports.ProvisionBootPath, error) {
	rows, err := s.IAM.Pool.Query(ctx, `WITH links AS (
		SELECT p.connection_id,p.owner_asset_a_id target,p.owner_asset_b_id peer,
			c.physical_port_a_id local_port,c.physical_port_b_id peer_port,p.planning_network_group,p.planning_plane,p.fact_state
		FROM cmdb.connection_period p JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id
		JOIN cmdb.revision_member m ON m.tenant_id=p.tenant_id AND m.revision_id=$2 AND m.section='connections' AND m.connections_ref=p.period_id
		WHERE p.tenant_id=$1 AND p.owner_asset_a_id=ANY($4) AND p.owner_asset_b_id=ANY($5) AND c.technology='ethernet'
		UNION ALL
		SELECT p.connection_id,p.owner_asset_b_id,p.owner_asset_a_id,c.physical_port_b_id,c.physical_port_a_id,p.planning_network_group,p.planning_plane,p.fact_state
		FROM cmdb.connection_period p JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id
		JOIN cmdb.revision_member m ON m.tenant_id=p.tenant_id AND m.revision_id=$2 AND m.section='connections' AND m.connections_ref=p.period_id
		WHERE p.tenant_id=$1 AND p.owner_asset_b_id=ANY($4) AND p.owner_asset_a_id=ANY($5) AND c.technology='ethernet'
	), eligible AS (
		SELECT DISTINCT ON(l.connection_id) l.* FROM links l
		JOIN cmdb.revision_member n ON n.tenant_id=$1 AND n.revision_id=$3 AND n.section='connections' AND n.object_id=l.connection_id
		JOIN cmdb.revision_member m ON m.tenant_id=$1 AND m.revision_id=$3 AND m.section='assets' AND m.object_id=l.peer
		JOIN cmdb.asset_version v ON v.tenant_id=m.tenant_id AND v.ci_id=m.assets_ref AND v.revision=m.version_number AND v.asset_type IN('switch','router')
		ORDER BY l.connection_id,(l.fact_state='planned') DESC
	)
	SELECT l.target,l.local_port,l.peer,l.peer_port,coalesce(l.planning_network_group,''),coalesce(l.planning_plane,''),
		coalesce(array_agg(DISTINCT CASE WHEN i.interface_kind='bmc' THEN 'bmc' ELSE i.network_purpose END)
			FILTER(WHERE i.network_purpose IS NOT NULL),'{}'),
		coalesce(array_agg(DISTINCT i.mac_address::text ORDER BY i.mac_address::text)
			FILTER(WHERE i.mac_address IS NOT NULL AND i.fact_state='observed'),'{}')
	FROM eligible l LEFT JOIN cmdb.network_interface_period i ON i.tenant_id=$1 AND i.owner_asset_id=l.target AND i.port_id=l.local_port
		AND EXISTS(SELECT 1 FROM cmdb.revision_member im WHERE im.tenant_id=i.tenant_id AND im.revision_id=$2 AND im.section='interfaces' AND im.interfaces_ref=i.period_id)
	WHERE l.local_port IS NOT NULL AND l.peer_port IS NOT NULL
	GROUP BY l.target,l.local_port,l.peer,l.peer_port,l.planning_network_group,l.planning_plane
	ORDER BY l.target,l.local_port,l.peer,l.peer_port`,
		actor.TenantID, revision, networkRevision, targets, switches)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.ProvisionBootPath
	for rows.Next() {
		var path ports.ProvisionBootPath
		if err = rows.Scan(&path.TargetID, &path.TargetPortID, &path.SwitchID, &path.SwitchPortID, &path.Group, &path.Plane, &path.Purposes, &path.ObservedMACs); err != nil {
			return nil, err
		}
		out = append(out, path)
	}
	return out, rows.Err()
}

// 交付快照必须包含同一物理端口的已实施配置；仅关联到交付设备不足以证明具体链路。
func (s *Service) ProvisionDeliveredBootPorts(ctx context.Context, actor iam.Principal, revisions, owners, portIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT p.port_id
	FROM unnest($2::uuid[],$3::uuid[],$4::uuid[]) path(revision_id,owner_id,port_id)
	JOIN cmdb.revision_network_member m ON m.tenant_id=$1 AND m.revision_id=path.revision_id
	  AND m.section='network_port_configurations' AND m.object_id=path.owner_id
	JOIN cmdb.network_port_configuration_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.port_config_ref
	  AND p.port_id=path.port_id AND p.admin_state IS DISTINCT FROM 'down'`, actor.TenantID, revisions, owners, portIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// Only the captured typed assembly can supply a compatibility model; this
// reference does not change the compute tray's own catalog binding.
const provisionRackCompatibilityJoin = `
 JOIN cmdb.asset_version tray ON tray.tenant_id=rm.tenant_id AND tray.ci_id=rm.assets_ref AND tray.revision=rm.version_number AND tray.asset_type='compute_tray'
 JOIN cmdb.revision_member rack ON rack.tenant_id=rm.tenant_id AND rack.revision_id=rm.revision_id AND rack.section='assets' AND rack.object_id=tray.parent_asset_id
 JOIN cmdb.asset_version system ON system.tenant_id=rack.tenant_id AND system.ci_id=rack.assets_ref AND system.revision=rack.version_number AND system.asset_type='rack_scale_system'
 JOIN cmdb.revision_member binding ON binding.tenant_id=rm.tenant_id AND binding.revision_id=rm.revision_id AND binding.section='bindings' AND binding.object_id=system.ci_id
 JOIN cmdb.model_binding_period inherited ON inherited.tenant_id=binding.tenant_id AND inherited.period_id=binding.bindings_ref
 JOIN cmdb.assembly_template assembly ON assembly.model_revision_id=inherited.model_revision_id AND assembly.asset_type='compute_tray'
   AND (tray.assembly_template_path=assembly.template_path OR starts_with(tray.assembly_template_path,assembly.template_path||'/'))`

const provisionExpectationJSON = `jsonb_build_object(
 'locations', (SELECT coalesce(jsonb_agg(jsonb_build_object('rack_id',pl.rack_id,'rack_name',rv.display_name,'u_start',pl.u_start,'u_height',pl.u_height,'fact_state',pl.fact_state) ORDER BY pl.rack_id,pl.u_start),'[]'::jsonb)
 FROM cmdb.rack_placement_period pl JOIN cmdb.revision_member pm ON pm.tenant_id=pl.tenant_id AND pm.revision_id=rm.revision_id AND pm.section='placements' AND pm.placements_ref=pl.period_id
 JOIN cmdb.revision_member rack ON rack.tenant_id=pm.tenant_id AND rack.revision_id=pm.revision_id AND rack.section='assets' AND rack.object_id=pl.rack_id
 JOIN cmdb.asset_version rv ON rv.tenant_id=rack.tenant_id AND rv.ci_id=rack.assets_ref AND rv.revision=rack.version_number
 WHERE pl.tenant_id=rm.tenant_id AND pl.asset_id=rm.object_id AND pl.fact_state='planned' AND pl.u_start IS NOT NULL AND pl.u_height IS NOT NULL),
 'provision_compatible_model_revision_id',CASE WHEN mb.model_revision_id IS NULL THEN compatibility.model_revision_id END,
 'provision_expected_gpu_count',CASE WHEN mb.model_revision_id IS NOT NULL THEN direct_gpu.quantity ELSE compatibility.gpu_quantity END)`

// The fallback uses the captured assembly member, never the full cabinet GPU
// quantity. A uniform published GB assembly can declare the total at its root.
const assemblyMemberGPUQuantity = `CASE
   WHEN assembly.member_model_revision_id IS NOT NULL THEN member_gpu.quantity
   WHEN capabilities.compute_platform IN ('gb200','gb300') AND assembly.quantity > 0
    AND root_gpu.quantity % assembly.quantity = 0
    AND (SELECT count(*) FROM cmdb.assembly_template
      WHERE model_revision_id=inherited.model_revision_id AND asset_type='compute_tray')=1
   THEN root_gpu.quantity/assembly.quantity
  END`

const assemblyMemberGPUJoins = `
  LEFT JOIN cmdb.infrastructure_profile capabilities ON capabilities.model_revision_id=inherited.model_revision_id
  LEFT JOIN LATERAL (SELECT sum(quantity)::integer AS quantity FROM cmdb.component_template
    WHERE model_revision_id=assembly.member_model_revision_id AND component_type='gpu') member_gpu ON true
  LEFT JOIN LATERAL (SELECT sum(quantity)::integer AS quantity FROM cmdb.component_template
    WHERE model_revision_id=inherited.model_revision_id AND component_type='gpu') root_gpu ON true`

const provisionExpectationJoins = `
 LEFT JOIN LATERAL (
  SELECT sum(quantity)::integer AS quantity FROM cmdb.component_template
  WHERE model_revision_id=mb.model_revision_id AND component_type='gpu'
 ) direct_gpu ON true
 LEFT JOIN LATERAL (
  SELECT inherited.model_revision_id,` + assemblyMemberGPUQuantity + ` AS gpu_quantity
  FROM (SELECT rm.tenant_id,rm.revision_id,rm.assets_ref,rm.version_number WHERE v.asset_type='compute_tray') rm ` + provisionRackCompatibilityJoin + assemblyMemberGPUJoins + `
  ORDER BY length(assembly.template_path) DESC LIMIT 1
 ) compatibility ON v.asset_type='compute_tray' AND mb.model_revision_id IS NULL`

func (s *Service) ProvisionRackCompatibility(ctx context.Context, actor iam.Principal, revision uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	out := map[uuid.UUID]uuid.UUID{}
	if len(ids) == 0 {
		return out, nil
	}
	if _, err := s.revisionAccess(importContext(ctx, &actor), s.IAM.Pool, revision, false); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT tray.ci_id,inherited.model_revision_id
 FROM cmdb.revision_member rm `+provisionRackCompatibilityJoin+`
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND rm.object_id=ANY($3)`, actor.TenantID, revision, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, model uuid.UUID
		if err = rows.Scan(&id, &model); err != nil {
			return nil, err
		}
		out[id] = model
	}
	return out, rows.Err()
}

func (s *Service) provisionInput(w http.ResponseWriter, r *http.Request) error {
	project, err := nonzeroID(r, "projectId")
	if err != nil {
		return err
	}
	params := r.URL.Query()
	revision, revErr := uuid.Parse(params.Get("cmdb_revision_id"))
	release, releaseErr := uuid.Parse(params.Get("kickoff_release_id"))
	if revErr != nil || releaseErr != nil || revision == uuid.Nil || release == uuid.Nil {
		return iam.Invalid
	}
	var deployment *uuid.UUID
	if raw := params.Get("deployment_id"); raw != "" {
		id, e := uuid.Parse(raw)
		if e != nil || id == uuid.Nil {
			return iam.Invalid
		}
		deployment = &id
	}
	actor := iam.Current(r)
	if err = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, actor, project, deployment, "cmdb.assets.read", false); err != nil {
		return err
	}
	manifest, err := s.revisionAccess(r, s.IAM.Pool, revision, false)
	if err != nil {
		return err
	}
	if manifest.ProjectId != project || !sameID(manifest.DeploymentId, deployment) {
		return iam.Missing
	}
	if s.ProvisionRelease == nil {
		return iam.Unavailable
	}
	ids, hash, err := s.ProvisionRelease(r.Context(), *actor, manifest, release)
	if err != nil {
		return err
	}
	section := params.Get("section")
	projection, ok := provisionProjections[section]
	if !ok {
		return iam.Invalid
	}
	asset, err := queryUUID(r, "asset_id")
	if err != nil || (section != "connections" && asset != uuid.Nil) || (section == "connections" && asset == uuid.Nil) {
		return iam.Invalid
	}
	if asset != uuid.Nil && !slices.Contains(ids, asset) {
		return iam.Missing
	}
	queryIDs := ids
	if asset != uuid.Nil {
		queryIDs = []uuid.UUID{asset}
	}
	access, err := s.scope(r, "cmdb.assets.read")
	if err != nil {
		return err
	}
	bindingContext, _ := json.Marshal([]any{project, deployment, release, revision, section, hash, manifest.CmdbRevision.SnapshotHash, access.TenantGrant, json.RawMessage(access.Grants), json.RawMessage(access.Pending)})
	cursorContext := "provision-input:" + string(bindingContext)
	if asset != uuid.Nil {
		cursorContext += ":" + asset.String()
	}
	cursor, binding, limit, err := catalogCursor(r, cursorContext)
	if err != nil {
		return err
	}

	// Page immutable member references before evaluating nested projections.
	query := projection.prefix + ` SELECT rm.version_ref,` + projection.body + ` FROM (
 SELECT rm.* FROM cmdb.revision_member rm ` + projection.filterJoin + `
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section=$4 AND rm.version_ref>$5 AND (` +
		projection.predicate + `) ORDER BY rm.version_ref LIMIT $6) rm
 ` + projection.join + ` ORDER BY rm.version_ref`
	rows, err := s.IAM.Pool.Query(r.Context(), query, actor.TenantID, revision, queryIDs, projection.section, cursor.ID, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []json.RawMessage{}
	var last uuid.UUID
	var next *string
	for rows.Next() {
		var id uuid.UUID
		var raw json.RawMessage
		if err = rows.Scan(&id, &raw); err != nil {
			return err
		}
		if len(items) == limit {
			next = nextCatalogCursor(binding, strconv.Itoa(limit), last)
			break
		}
		item := projection.value()
		if err = json.Unmarshal(raw, item); err != nil {
			return err
		}
		if raw, err = json.Marshal(item); err != nil {
			return err
		}
		items = append(items, raw)
		last = id
	}
	if err = rows.Err(); err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"section": section, "project_id": project, "deployment_id": deployment,
		"kickoff_release_id": release, "cmdb_revision": manifest.CmdbRevision, "source_snapshot_hash": manifest.CmdbRevision.SnapshotHash,
		"schema_version": "cmdb.consumer.v1", "device_set_hash": hash, "generated_at": time.Now().UTC(),
		"items": items, "has_more": next != nil, "next_cursor": next,
	})
	if err != nil {
		return err
	}
	var response c.CmdbProvisionInputResponse
	if err = json.Unmarshal(body, &response); err != nil {
		return err
	}
	iam.EngineeringAudit(r, &project, deployment)
	w.Header().Set("ETag", `"`+manifest.CmdbRevision.SnapshotHash+`"`)
	iam.JSON(w, 200, response)
	return nil
}

type provisionProjection struct {
	section, prefix, filterJoin, predicate, join, body string
	value                                              func() any
}

func provisionItem[T any]() any { return new(T) }

const provisionMembers = `WITH target_ci AS (
 SELECT unnest($3::uuid[]) id
 UNION SELECT rm.object_id FROM cmdb.revision_member rm JOIN cmdb.hardware_component_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.components_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='components' AND p.root_asset_id=ANY($3)
 UNION SELECT rm.object_id FROM cmdb.revision_member rm JOIN cmdb.network_interface_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.interfaces_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='interfaces' AND p.owner_asset_id=ANY($3)
 UNION SELECT rm.object_id FROM cmdb.revision_member rm JOIN cmdb.network_port_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.ports_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='ports' AND p.owner_asset_id=ANY($3)
 UNION SELECT rm.object_id FROM cmdb.revision_member rm JOIN cmdb.hardware_slot p ON p.tenant_id=rm.tenant_id AND p.ci_id=rm.slots_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='slots' AND p.root_asset_id=ANY($3)
 UNION SELECT rm.object_id FROM cmdb.revision_member rm JOIN cmdb.mig_resource p ON p.tenant_id=rm.tenant_id AND p.ci_id=rm.object_id
 JOIN cmdb.revision_member parent ON parent.tenant_id=rm.tenant_id AND parent.revision_id=rm.revision_id AND parent.section='components' AND parent.object_id=p.parent_gpu_ci_id
 JOIN cmdb.hardware_component_period gpu ON gpu.tenant_id=parent.tenant_id AND gpu.period_id=parent.components_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='mig_resources' AND gpu.root_asset_id=ANY($3))`

const provisionModels = `WITH RECURSIVE target_models(id) AS (
 SELECT mb.model_revision_id FROM cmdb.revision_member rm JOIN cmdb.model_binding_period mb ON mb.tenant_id=rm.tenant_id AND mb.period_id=rm.bindings_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='bindings' AND rm.object_id=ANY($3)
 UNION SELECT inherited.model_revision_id FROM cmdb.revision_member rm ` + provisionRackCompatibilityJoin + `
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND rm.object_id=ANY($3)
 UNION SELECT p.model_revision_id FROM cmdb.revision_member rm JOIN cmdb.hardware_component_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.components_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='components' AND p.root_asset_id=ANY($3) AND p.model_revision_id IS NOT NULL),
 edges AS (SELECT model_revision_id parent,component_model_revision_id child FROM cmdb.component_template WHERE component_model_revision_id IS NOT NULL
 UNION ALL SELECT model_revision_id,member_model_revision_id FROM cmdb.assembly_template WHERE member_model_revision_id IS NOT NULL),
 models(id) AS (SELECT id FROM target_models UNION SELECT e.child FROM models m JOIN edges e ON e.parent=m.id)`

const provisionObsJoin = `JOIN cmdb.fact_observation o ON o.tenant_id=rm.tenant_id AND o.observation_id=rm.observations_ref`
const provisionObsSource = provisionObsJoin + ` JOIN cmdb.observation_batch b ON b.tenant_id=o.tenant_id AND b.batch_id=o.batch_id JOIN cmdb.observation_producer producer ON producer.producer_id=b.producer_id`
const provisionObsFilter = `rm.object_id IN (SELECT id FROM target_ci) AND o.status='accepted'`
const provisionObsProvenance = `jsonb_strip_nulls(jsonb_build_object('source_system',producer.source_system,'source_object_id',b.source_object_id,'source_revision_id',b.source_revision_id,'collector_id',producer.collector_id,'collector_version',b.collector_version,'evidence_ref',coalesce(o.assertion->>'evidence_ref',b.evidence_ref),'observed_at',o.observed_at,'received_at',o.received_at,'authority_policy_revision',b.authority_policy_revision))`

var provisionProjections = func() map[string]provisionProjection {
	out := map[string]provisionProjection{
		"devices":         {"assets", "", "", "rm.object_id=ANY($3)", provisionAssetJoin + provisionExpectationJoins, provisionAssetJSON + "||" + provisionExpectationJSON, provisionItem[c.CmdbAsset]},
		"model_revisions": {"models", provisionModels, "", "rm.object_id IN(SELECT id FROM models)", "JOIN cmdb.model_revision m ON m.model_revision_id=rm.models_ref", `(` + revisionJSON + `)||jsonb_build_object('state',coalesce((SELECT tr.to_state FROM cmdb.model_revision_transition tr JOIN cmdb.revision snapshot ON snapshot.tenant_id=rm.tenant_id AND snapshot.revision_id=rm.revision_id WHERE tr.model_revision_id=m.model_revision_id AND tr.recorded_at<=snapshot.known_at ORDER BY tr.recorded_at DESC,tr.transition_id DESC LIMIT 1),(SELECT tr.from_state FROM cmdb.model_revision_transition tr WHERE tr.model_revision_id=m.model_revision_id ORDER BY tr.recorded_at,tr.transition_id LIMIT 1),m.state))`, provisionItem[c.CmdbModelRevision]},
		"expected_components": {"expected_components", "", `JOIN cmdb.expected_component p ON p.tenant_id=rm.tenant_id AND p.expectation_id=rm.expected_components_ref`,
			"p.asset_id=ANY($3)", `JOIN cmdb.expected_component p ON p.tenant_id=rm.tenant_id AND p.expectation_id=rm.expected_components_ref JOIN cmdb.component_template t ON t.model_revision_id=p.model_revision_id AND t.template_path=p.template_path`,
			`jsonb_build_object('expectation_id',p.expectation_id,'parent_asset_ci_id',p.asset_id,'component_type',t.component_type,'model_revision_id',t.component_model_revision_id,'slot_ci_id',NULL,'quantity',p.quantity,'fact_state','expected','provenance','[]'::jsonb)`, provisionItem[c.CmdbTopologyExpectedComponent]},
		"slots": {"slots", "", revisionEngineeringQueries["slots"].join, "p.root_asset_id=ANY($3)", revisionEngineeringQueries["slots"].join,
			`jsonb_build_object('slot_ci_id',p.ci_id,'parent_asset_ci_id',p.root_asset_id,'slot_type',p.slot_type,'slot_name',p.slot_name,'position',NULLIF(p.position,''),'capacity',1,'supported_component_types',p.supported_component_types,'fact_state','observed','provenance',p.provenance)`, provisionItem[c.CmdbTopologySlot]},
		"external_refs": {"external_refs", provisionMembers, "", "rm.object_id IN (SELECT id FROM target_ci)", `JOIN cmdb.external_ref p ON p.tenant_id=rm.tenant_id AND p.external_ref_id=rm.external_refs_ref`,
			`to_jsonb(p)||jsonb_build_object('identifier_value',p.normalized_value,'recorded_to',NULL)`, provisionItem[c.CmdbExternalRef]},
		"observed_facts": {"observations", provisionMembers, provisionObsJoin, provisionObsFilter, provisionObsSource,
			`jsonb_build_object('fact_id',o.observation_id,'ci_id',o.ci_id,'field_path',o.field_path,'value',o.assertion->'value','value_state',o.value_state,'fact_state',o.fact_state,'provenance',` + provisionObsProvenance + `,'valid_from',o.observed_at,'valid_to',NULL,'recorded_from',o.received_at,'recorded_to',NULL)`, provisionItem[c.CmdbEngineeringFact]},
		"observed_software_facts": {"observations", provisionMembers, provisionObsJoin, provisionObsFilter + ` AND o.field_path='software.installed' AND o.value_state='VALUE'`, provisionObsSource,
			`jsonb_build_object('fact_id',o.observation_id,'ci_id',o.ci_id,'component_ci_id',o.assertion#>'{value,component_ci_id}','software_family',o.assertion#>'{value,software_family}','version',o.assertion#>'{value,version}','observed_at',o.observed_at,'provenance',` + provisionObsProvenance + `,'fact_state',o.fact_state)`, provisionItem[c.CmdbObservedSoftwareFact]},
	}
	direct := func(section, predicate string, value func() any) {
		base := revisionEngineeringQueries[section]
		out[section] = provisionProjection{base.section, "", base.join, predicate, base.join, base.body, value}
	}
	direct("components", "p.root_asset_id=ANY($3)", provisionItem[c.CmdbHardwareComponent])
	direct("interfaces", "p.owner_asset_id=ANY($3)", provisionItem[c.CmdbInterface])
	direct("ports", "p.owner_asset_id=ANY($3)", provisionItem[c.CmdbPort])
	direct("realizations", `EXISTS(SELECT 1 FROM cmdb.revision_member x JOIN cmdb.expected_component e ON e.tenant_id=x.tenant_id AND e.expectation_id=x.expected_components_ref WHERE x.tenant_id=rm.tenant_id AND x.revision_id=rm.revision_id AND x.section='expected_components' AND e.expectation_id=p.expectation_id AND e.asset_id=ANY($3))`, provisionItem[c.CmdbComponentRealization])
	direct("connections", "(p.owner_asset_a_id=ANY($3) OR p.owner_asset_b_id=ANY($3)) AND p.fact_state='planned'", provisionItem[c.CmdbConnection])
	connections := out["connections"]
	connections.body = namedConnectionsBody()
	out["connections"] = connections
	return out
}()
