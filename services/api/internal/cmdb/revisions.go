package cmdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

func revisionHash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Resolve grants and pending claims once for the captured asset set. The same
// current-visibility rules apply to each asset, regardless of the snapshot age.
const revisionDeniedAssetsSQL = `WITH captured AS MATERIALIZED (
 SELECT c.ci_id FROM cmdb.revision_member rm
 JOIN cmdb.ci c ON c.tenant_id=rm.tenant_id AND c.ci_id=rm.object_id
 WHERE rm.tenant_id=$1 AND rm.revision_id=$6 AND rm.section='assets'
), pending AS MATERIALIZED (
 SELECT pa.ci_id,pa.creator_id,pa.authorization_project_id,pa.authorization_deployment_id
 FROM cmdb.pending_asset_access pa WHERE pa.tenant_id=$1 AND pa.consumed_at IS NULL
), pending_visible AS (
 SELECT DISTINCT p.ci_id FROM pending p
 JOIN jsonb_to_recordset($5::jsonb) AS g(project_id uuid,deployment_id uuid)
 ON p.authorization_project_id=g.project_id AND (g.deployment_id IS NULL OR g.deployment_id=p.authorization_deployment_id)
 WHERE p.creator_id=$2
), assigned_visible AS (
 SELECT a.ci_id FROM cmdb.project_ci_assignment a
 JOIN jsonb_to_recordset($4::jsonb) AS g(project_id uuid,deployment_id uuid)
 ON a.project_id=g.project_id AND (g.deployment_id IS NULL OR a.deployment_id=g.deployment_id)
 WHERE NOT $3::boolean AND a.tenant_id=$1 AND a.recorded_to IS NULL
 AND tstzrange(a.valid_from,a.valid_to,'[)') @> now()
)
SELECT EXISTS(
 SELECT ci_id FROM captured
 EXCEPT
 (
  SELECT ci_id FROM pending_visible
  UNION ALL
  ((SELECT ci_id FROM assigned_visible UNION ALL SELECT ci_id FROM captured WHERE $3::boolean)
   EXCEPT SELECT ci_id FROM pending)
 )
)`

func (s *Service) revisionAccess(r *http.Request, db database.DBTX, id uuid.UUID, write bool) (contract.CmdbRevisionManifest, error) {
	var m contract.CmdbRevisionManifest
	var raw []byte
	if e := db.QueryRow(r.Context(), `SELECT manifest FROM cmdb.revision WHERE tenant_id=$1 AND revision_id=$2`, iam.Current(r).TenantID, id).Scan(&raw); e != nil {
		if e == pgx.ErrNoRows {
			return m, failure(404, "REVISION_NOT_FOUND", "CMDB revision not found")
		}
		return m, e
	}
	if e := json.Unmarshal(raw, &m); e != nil {
		return m, e
	}
	permission := "cmdb.assets.read"
	if write {
		permission = "cmdb.assets.update"
	}
	if e := s.Projects.CheckEngineeringScope(r.Context(), db, iam.Current(r), m.ProjectId, m.DeploymentId, permission, write); e != nil {
		return m, e
	}
	scope, e := s.scopeWithDB(r, db, permission)
	if e != nil {
		return m, e
	}
	var denied bool
	e = db.QueryRow(r.Context(), revisionDeniedAssetsSQL, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id).Scan(&denied)
	if denied {
		return m, iam.Denied
	}
	return m, e
}
func (s *Service) getCMDBRevision(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "revisionId")
	if e != nil {
		return e
	}
	m, e := s.revisionAccess(r, s.IAM.Pool, id, false)
	if e != nil {
		return e
	}
	w.Header().Set("ETag", `"`+m.CmdbRevision.SnapshotHash+`"`)
	iam.JSON(w, 200, contract.CmdbRevisionResponse{Data: m})
	return nil
}

// Each section resolves exact immutable typed rows. recorded_to is knowledge closure,
// not content: a later correction cannot alter the version captured here.
type revisionSection struct{ name, query string }

const revisionTime = ` AND tstzrange(p.valid_from,p.valid_to,'[)') @> $3::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz`
const revisionAssetSet = `SELECT object_id FROM cmdb.revision_member WHERE revision_id=$2 AND section='assets'`
const revisionComponentSet = `SELECT object_id FROM cmdb.revision_member WHERE revision_id=$2 AND section='components'`
const revisionCISet = `SELECT object_id FROM cmdb.revision_member WHERE revision_id=$2 AND section IN('assets','components','slots','ports','interfaces','mig_resources')`

// 新快照尚无行数统计。用哈希子查询判定端点归属，避免按连接反复扫描快照成员。
var revisionSections = []revisionSection{
	{"cables", `SELECT p.cable_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.cable_period p WHERE p.tenant_id=$1 AND p.cable_id IN (` + revisionAssetSet + `)` + revisionTime},
	{"assignments", `SELECT p.ci_id,p.assignment_id,p.revision,to_jsonb(p)-'recorded_to' FROM cmdb.project_ci_assignment p WHERE p.tenant_id=$1 AND p.ci_id IN (` + revisionAssetSet + `)` + revisionTime},
	{"bindings", `SELECT p.asset_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.model_binding_period p WHERE p.tenant_id=$1 AND p.asset_id IN (` + revisionAssetSet + `)` + revisionTime},
	{"components", `SELECT p.ci_id,p.period_id,0::bigint,(to_jsonb(p)-'recorded_to')||jsonb_build_object('component_type',h.component_type,'snapshot_display_name',c.display_name) FROM cmdb.hardware_component_period p JOIN cmdb.hardware_component h USING(tenant_id,ci_id) JOIN cmdb.ci c USING(tenant_id,ci_id) WHERE p.tenant_id=$1 AND p.root_asset_id IN (` + revisionAssetSet + `)` + revisionTime},
	{"slots", `SELECT p.ci_id,p.ci_id,0::bigint,to_jsonb(p) FROM cmdb.hardware_slot p WHERE p.tenant_id=$1 AND p.root_asset_id IN (` + revisionAssetSet + `) AND p.created_at<=$3 AND p.created_at<=$4`},
	{"installations", `SELECT p.installation_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.component_installation p WHERE p.tenant_id=$1 AND p.asset_id IN (` + revisionAssetSet + `)` + revisionTime},
	{"realizations", `SELECT p.realization_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.component_realization_period p WHERE p.tenant_id=$1 AND p.component_id IN (` + revisionComponentSet + `)` + revisionTime},
	{"ports", `SELECT p.ci_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.network_port_period p WHERE p.tenant_id=$1 AND p.owner_asset_id IN (` + revisionAssetSet + `)` + revisionTime},
	{"interfaces", `SELECT p.ci_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.network_interface_period p WHERE p.tenant_id=$1 AND p.owner_asset_id IN (` + revisionAssetSet + `)` + revisionTime},
	{"connections", `SELECT p.connection_id,p.period_id,0::bigint,(to_jsonb(p)-ARRAY['recorded_to','planning_network_group','planning_plane','planning_rail','planning_bond_id','planning_bond_owner_id','planning_bond_member_count','planning_unit','planning_compute_pod','planning_line_rate_bps','planning_endpoint_a_affinity','planning_network_purpose','planning_fabric_id','planning_fabric_type','planning_optical_assembly','planning_roce_version'])||(to_jsonb(c)-'revision')||` + connectionPlanningJSON + ` FROM cmdb.connection_period p JOIN cmdb.physical_connection c ON c.ci_id=p.connection_id AND c.tenant_id=p.tenant_id WHERE p.tenant_id=$1 AND coalesce(c.endpoint_a_id IN (` + revisionCISet + `),false) AND coalesce(c.endpoint_b_id IN (` + revisionCISet + `),false) AND (c.cable_id IS NULL OR c.cable_id IN (` + revisionAssetSet + `))` + revisionTime},
	{"placements", `SELECT p.placement_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.rack_placement_period p WHERE p.tenant_id=$1 AND p.rack_id IN (` + revisionAssetSet + `) AND p.asset_id IN (` + revisionAssetSet + `)` + revisionTime},
	{"hardware_relations", `SELECT p.relationship_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.hardware_relation_period p WHERE p.tenant_id=$1 AND p.from_ci_id IN (` + revisionComponentSet + `) AND p.to_ci_id IN (` + revisionComponentSet + `)` + revisionTime},
	{"mig_configurations", `SELECT p.gpu_id,p.period_id,0::bigint,to_jsonb(p)-'recorded_to' FROM cmdb.mig_configuration_period p WHERE p.tenant_id=$1 AND p.gpu_id IN (` + revisionComponentSet + `)` + revisionTime},
	{"mig_resources", `SELECT p.ci_id,p.period_id,0::bigint,(to_jsonb(p)-'recorded_to')||to_jsonb(m) FROM cmdb.mig_resource_period p JOIN cmdb.mig_resource m USING(tenant_id,ci_id) WHERE p.tenant_id=$1 AND m.parent_gpu_ci_id IN (` + revisionComponentSet + `)` + revisionTime},
	{"external_refs", `SELECT p.ci_id,p.external_ref_id,0::bigint,(to_jsonb(p)-'recorded_to'-'manufacturer_id')||CASE WHEN p.manufacturer_id IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('manufacturer_id',p.manufacturer_id) END FROM cmdb.external_ref p WHERE p.tenant_id=$1 AND p.ci_id IN (` + revisionCISet + `)` + revisionTime},
	{"observations", `SELECT p.ci_id,p.observation_id,0::bigint,to_jsonb(p) FROM cmdb.fact_observation p
	 WHERE p.tenant_id=$1 AND p.ci_id IN (` + revisionCISet + `) AND p.observed_at<=$3 AND p.received_at<=$4
	 UNION ALL
	 SELECT d.target_ci_id,p.observation_id,0::bigint,to_jsonb(p)
	 FROM cmdb.identity_decision d JOIN cmdb.fact_observation p USING(tenant_id,observation_id)
	 WHERE d.tenant_id=$1 AND d.target_ci_id IN (` + revisionComponentSet + `) AND p.ci_id NOT IN (` + revisionCISet + `)
	  AND p.field_path='hardware.inventory' AND p.status='candidate' AND p.value_state='VALUE'
	  AND d.decision IN ('same_ci','separate_ci') AND d.decided_at<=$4 AND p.observed_at<=$3 AND p.received_at<=$4`},
}

type revisionTuple struct {
	Object  uuid.UUID
	Version uuid.UUID
	Number  int64
	Hash    string
}

func storeRevisionSection(r *http.Request, tx pgx.Tx, tenant, id uuid.UUID, name string, rows pgx.Rows) ([]revisionTuple, error) {
	tuples := []revisionTuple{}
	data := [][]any{}
	for rows.Next() {
		var t revisionTuple
		var raw json.RawMessage
		if e := rows.Scan(&t.Object, &t.Version, &t.Number, &raw); e != nil {
			rows.Close()
			return nil, e
		}
		var canonical any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if e := decoder.Decode(&canonical); e != nil {
			rows.Close()
			return nil, e
		}
		t.Hash = revisionHash(canonical)
		tuples = append(tuples, t)
		var label *string
		if name == "components" {
			if value, ok := canonical.(map[string]any)["snapshot_display_name"].(string); ok {
				label = &value
			}
		}
		data = append(data, []any{tenant, id, name, t.Object, t.Version, t.Number, t.Hash, t.Version, label})
	}
	e := rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	_, e = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "revision_member"}, []string{"tenant_id", "revision_id", "section", "object_id", "version_ref", "version_number", "content_hash", name + "_ref", "display_name"}, pgx.CopyFromRows(data))
	sort.Slice(tuples, func(i, j int) bool {
		a, b := tuples[i], tuples[j]
		if a.Object != b.Object {
			return a.Object.String() < b.Object.String()
		}
		if a.Version != b.Version {
			return a.Version.String() < b.Version.String()
		}
		return a.Number < b.Number
	})
	return tuples, e
}
func (s *Service) captureCMDBRevision(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbRevisionCreate
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if in.ProjectId == uuid.Nil || in.ValidAt.IsZero() || in.SourceRevisionIds == nil {
		return iam.Invalid
	}
	if in.AssetIds != nil {
		seen := map[uuid.UUID]bool{}
		for _, id := range *in.AssetIds {
			if id == uuid.Nil || seen[id] {
				return iam.Invalid
			}
			seen[id] = true
		}
	}
	result, e := s.commandTransaction(r, iam.Current(r).TenantID, "cmdb.revision.capture", in, func(tx pgx.Tx, id uuid.UUID) error { _, e := s.revisionAccess(r, tx, id, true); return e }, func(tx pgx.Tx) (commandResult, error) {
		return s.applyRevisionCapture(r, tx, in)
	}, true)
	if e != nil {
		var pgerr *pgconn.PgError
		if errors.As(e, &pgerr) && (pgerr.Code == "40001" || pgerr.Code == "23505") {
			return failure(409, "REVISION_CAPTURE_RETRY", "Concurrent capture completed; retry this request with the same idempotency key")
		}
		return e
	}
	var response contract.CmdbRevisionResponse
	if e = json.Unmarshal(result.Body, &response); e != nil {
		return e
	}
	w.Header().Set("ETag", `"`+response.Data.CmdbRevision.SnapshotHash+`"`)
	iam.JSON(w, result.Status, json.RawMessage(result.Body))
	return nil
}

func (s *Service) applyRevisionCapture(r *http.Request, tx pgx.Tx, in contract.CmdbRevisionCreate) (commandResult, error) {
	return s.captureRevision(r, tx, in, "cmdb.assets.update", "cmdb.assets.update", false, true)
}

func (s *Service) captureRevision(r *http.Request, tx pgx.Tx, in contract.CmdbRevisionCreate, permission, visibility string, placementContext, engineeringWrite bool, ipPlans ...uuid.UUID) (commandResult, error) {
	return s.captureRevisionMembers(r, tx, in, permission, visibility, placementContext, engineeringWrite, nil, ipPlans...)
}

func (s *Service) captureRevisionMembers(r *http.Request, tx pgx.Tx, in contract.CmdbRevisionCreate, permission, visibility string, placementContext, engineeringWrite bool, planningConnections []uuid.UUID, ipPlans ...uuid.UUID) (commandResult, error) {
	var result commandResult
	p := iam.Current(r)
	if e := s.Projects.CheckEngineeringScope(r.Context(), tx, p, in.ProjectId, in.DeploymentId, permission, engineeringWrite); e != nil {
		return result, e
	}
	iam.EngineeringAudit(r, &in.ProjectId, in.DeploymentId)
	var known time.Time
	if e := tx.QueryRow(r.Context(), `SELECT transaction_timestamp()`).Scan(&known); e != nil {
		return result, e
	}
	id := uuid.New()
	valid := in.ValidAt.UTC().Truncate(time.Microsecond)
	// The project membership is evaluated at the requested engineering time; visibility remains current.
	scope, e := s.scopeWithDB(r, tx, visibility)
	if e != nil {
		return result, e
	}
	var requested []uuid.UUID
	if in.AssetIds != nil {
		requested = *in.AssetIds
	}
	assetFilter := `($10::uuid[] IS NULL OR a.ci_id=ANY($10))`
	assetContext := ""
	if placementContext && in.AssetIds != nil {
		// NVL72 的托盘通常只有父柜有正式落位。捕获同一截面的父链和机柜，
		// 保留原事实层，交付成员仍由 Provision 的目标清单单独定义。
		assetContext = `RECURSIVE assembly_context(ci_id) AS (
 SELECT unnest($10::uuid[])
 UNION
 SELECT v.parent_asset_id FROM assembly_context a JOIN LATERAL (
  SELECT parent_asset_id FROM cmdb.asset_version
  WHERE tenant_id=$1 AND ci_id=a.ci_id AND updated_at<=$7 AND created_at<=$6
  ORDER BY revision DESC LIMIT 1
 ) v ON v.parent_asset_id IS NOT NULL
), placement_context AS (
 SELECT ci_id FROM assembly_context
 UNION
 SELECT p.rack_id FROM cmdb.rack_placement_period p JOIN assembly_context a ON a.ci_id=p.asset_id
 WHERE p.tenant_id=$1 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $6::timestamptz
 AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $7::timestamptz
), `
		assetFilter = `a.ci_id IN (SELECT ci_id FROM placement_context)`
	}
	// 先确定项目成员，再为每个 CI 按索引取唯一版本，避免排序所有历史版本的大字段。
	rows, e := tx.Query(r.Context(), `WITH `+assetContext+`project_assets AS MATERIALIZED (
 SELECT DISTINCT a.ci_id FROM cmdb.project_ci_assignment a
 WHERE a.tenant_id=$1 AND a.project_id=$8 AND ($9::uuid IS NULL OR a.deployment_id=$9)
 AND `+assetFilter+`
 AND tstzrange(a.valid_from,a.valid_to,'[)') @> $6::timestamptz
 AND tstzrange(a.recorded_from,a.recorded_to,'[)') @> $7::timestamptz
)
SELECT v.ci_id,v.ci_id,v.revision,to_jsonb(v)
FROM project_assets a JOIN cmdb.ci c ON c.tenant_id=$1 AND c.ci_id=a.ci_id
JOIN LATERAL (
 SELECT * FROM cmdb.asset_version v WHERE v.tenant_id=c.tenant_id AND v.ci_id=c.ci_id
 AND v.updated_at<=$7 AND v.created_at<=$6 ORDER BY v.revision DESC LIMIT 1
) v ON true
WHERE `+directVisibleCI, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, valid, known, in.ProjectId, in.DeploymentId, requested)
	if e != nil {
		return result, e
	}
	assets, e := storeRevisionSection(r, tx, *p.TenantID, id, "assets", rows)
	if e != nil {
		return result, e
	}
	if in.AssetIds != nil {
		visible := len(assets)
		if placementContext {
			requestedSet := make(map[uuid.UUID]struct{}, len(requested))
			for _, assetID := range requested {
				requestedSet[assetID] = struct{}{}
			}
			visible = 0
			for _, asset := range assets {
				if _, selected := requestedSet[asset.Object]; selected {
					visible++
				}
			}
		}
		if visible != len(requested) {
			return result, failure(422, "REVISION_ASSET_SCOPE_MISMATCH", "Every selected asset must belong to the requested scope and be authorized")
		}
	}
	m := contract.CmdbRevisionManifest{TenantId: *p.TenantID, ProjectId: in.ProjectId, DeploymentId: in.DeploymentId, ValidAt: valid, KnownAt: known, SourceRevisionIds: in.SourceRevisionIds, ModelRevisionIds: []uuid.UUID{}, IpPlanRevisionIds: append([]uuid.UUID{}, ipPlans...)}
	add := func(name string, tuples []revisionTuple) {
		m.Sections = append(m.Sections, struct {
			Count        int    `json:"count"`
			Section      string `json:"section"`
			SnapshotHash string `json:"snapshot_hash"`
		}{len(tuples), name, revisionHash(tuples)})
	}
	assetIDs := []uuid.UUID{}
	for _, a := range assets {
		assetIDs = append(assetIDs, a.Object)
	}
	m.AssetSetHash = revisionHash(assetIDs)
	add("assets", assets)
	sections := append([]revisionSection{}, revisionSections...)
	for _, kind := range []string{"component", "slot", "interface", "port"} {
		sections = append(sections, revisionSection{"expected_" + kind + "s", `SELECT p.expectation_id,p.expectation_id,0::bigint,to_jsonb(p) FROM cmdb.expected_` + kind + ` p JOIN cmdb.model_binding_period b ON b.binding_id=p.binding_id WHERE p.tenant_id=$1 AND b.period_id IN(SELECT version_ref FROM cmdb.revision_member WHERE revision_id=$2 AND section='bindings') AND $3::timestamptz IS NOT NULL AND $4::timestamptz IS NOT NULL`})
	}
	for _, section := range sections {
		query := section.query
		args := []any{*p.TenantID, id, valid, known}
		selected := section.name == "connections" && planningConnections != nil
		if selected {
			query += " AND p.fact_state='planned' AND p.connection_id=ANY($5::uuid[])"
			args = append(args, planningConnections)
		}
		rows, e := tx.Query(r.Context(), query, args...)
		if e != nil {
			return result, e
		}
		tuples, e := storeRevisionSection(r, tx, *p.TenantID, id, section.name, rows)
		if e != nil {
			return result, e
		}
		if selected && len(tuples) != len(planningConnections) {
			return result, failure(409, "PLANNING_CONNECTION_SCOPE_CHANGED", "部分已确认端接在当前有效时间缺少可见的双端或线缆，请核对对应规划。")
		}
		add(section.name, tuples)
	}
	rows, e = tx.Query(r.Context(), `WITH RECURSIVE models(id) AS (
 SELECT b.model_revision_id FROM cmdb.model_binding_period b JOIN cmdb.revision_member rm ON rm.bindings_ref=b.period_id WHERE rm.revision_id=$1
 UNION SELECT h.model_revision_id FROM cmdb.hardware_component_period h JOIN cmdb.revision_member rm ON rm.components_ref=h.period_id WHERE rm.revision_id=$1 AND h.model_revision_id IS NOT NULL
 UNION SELECT (cp.planning_optical_assembly->>'model_revision_id')::uuid
 FROM cmdb.connection_period cp JOIN cmdb.revision_member rm ON rm.tenant_id=cp.tenant_id AND rm.connections_ref=cp.period_id
 WHERE rm.revision_id=$1 AND cp.planning_optical_assembly IS NOT NULL
 UNION SELECT o.value::uuid
 FROM cmdb.revision_member rm JOIN cmdb.asset_version v
   ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
 CROSS JOIN LATERAL jsonb_each_text(v.attributes#>'{reviewed_import,engineering}') o
 WHERE rm.revision_id=$1 AND rm.section='assets'
   AND (o.key LIKE 'expected.optic.%.model_revision_id' OR o.key IN ('optics.a.model_revision_id','optics.b.model_revision_id'))
   AND o.value ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$'
 UNION SELECT edge.child FROM models m JOIN (
 SELECT model_revision_id parent,component_model_revision_id child FROM cmdb.component_template WHERE component_model_revision_id IS NOT NULL
 UNION ALL SELECT model_revision_id,member_model_revision_id FROM cmdb.assembly_template WHERE member_model_revision_id IS NOT NULL
 ) edge ON edge.parent=m.id)
 SELECT p.model_revision_id,p.model_revision_id,0::bigint,to_jsonb(p)-'state' FROM cmdb.model_revision p WHERE p.model_revision_id IN(SELECT id FROM models)`, id)
	if e != nil {
		return result, e
	}
	models, e := storeRevisionSection(r, tx, *p.TenantID, id, "models", rows)
	if e != nil {
		return result, e
	}
	for _, model := range models {
		m.ModelRevisionIds = append(m.ModelRevisionIds, model.Object)
	}
	add("models", models)
	networkSections, e := captureNetworkMembers(r, tx, *p.TenantID, id, valid, known)
	if e != nil {
		return result, e
	}
	for _, section := range networkRevisionSections {
		add(section.name, networkSections[section.name])
	}
	// Hash the stable manifest content before adding its generated identity/time envelope.
	snapshotHash := revisionHash(m)
	m.CmdbRevision = contract.CmdbRevisionRef{RevisionId: id, Revision: 1, SchemaVersion: "cmdb.revision.v1", SnapshotHash: snapshotHash, CreatedAt: known}
	manifest, e := json.Marshal(m)
	if e != nil {
		return result, e
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.revision(revision_id,tenant_id,project_id,deployment_id,valid_at,known_at,schema_version,snapshot_hash,asset_set_hash,source_revision_ids,manifest,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$6)`, id, p.TenantID, in.ProjectId, in.DeploymentId, valid, known, m.CmdbRevision.SchemaVersion, snapshotHash, m.AssetSetHash, in.SourceRevisionIds, manifest, p.UserID)
	if e != nil {
		return result, e
	}
	result.ID = id
	result.Status = 201
	result.Body, e = json.Marshal(contract.CmdbRevisionResponse{Data: m})
	return result, e
}
