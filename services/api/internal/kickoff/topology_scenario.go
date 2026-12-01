package kickoff

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

type topologyPreparationFacts interface {
	ReadRevision(context.Context, iam.Principal, uuid.UUID) (cm.CmdbRevisionManifest, error)
	CheckTopologyPreparation(context.Context, iam.Principal, uuid.UUID, []uuid.UUID, []string) ([]k.KickoffRuleResult, error)
}
type topologyDraft struct {
	ID, Version     uuid.UUID
	Revision        int64
	Assets          []uuid.UUID
	Views           []string
	State           string
	CMDB, Readiness *uuid.UUID
	Updated         time.Time
}

func draftJSON(v topologyDraft, p uuid.UUID, d *uuid.UUID) map[string]any {
	return map[string]any{"scope": map[string]any{"project_id": p, "deployment_id": d}, "scenario_key": "topology", "scenario_revision_id": v.Version, "revision": v.Revision, "state": v.State, "cmdb_revision_id": v.CMDB, "readiness_id": v.Readiness, "current_release_id": nil, "publication_state": "not_started", "ip_plan_revision_id": nil, "updated_at": v.Updated}
}
func (s *Service) loadTopology(r *http.Request, p uuid.UUID, d *uuid.UUID, tx pgx.Tx) (v topologyDraft, e error) {
	v = topologyDraft{ID: uuid.NewSHA1(p, []byte("topology:"+uuidText(d))), Version: uuid.NewSHA1(p, []byte("topology:initial:"+uuidText(d))), Revision: 1, Assets: []uuid.UUID{}, Views: []string{}, State: "not_started", Updated: time.Now().UTC()}
	const sql = `SELECT scenario_id,scenario_revision_id,revision,asset_ids,view_scope,state,cmdb_revision_id,readiness_id,updated_at FROM kickoff.scenario_topology WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid`
	if tx != nil {
		e = tx.QueryRow(r.Context(), sql+` FOR UPDATE`, iam.Current(r).TenantID, p, d).Scan(&v.ID, &v.Version, &v.Revision, &v.Assets, &v.Views, &v.State, &v.CMDB, &v.Readiness, &v.Updated)
	} else {
		e = s.IAM.Pool.QueryRow(r.Context(), sql, iam.Current(r).TenantID, p, d).Scan(&v.ID, &v.Version, &v.Revision, &v.Assets, &v.Views, &v.State, &v.CMDB, &v.Readiness, &v.Updated)
	}
	if e == pgx.ErrNoRows {
		e = nil
	}
	return
}
func uuidText(v *uuid.UUID) string {
	if v == nil {
		return ""
	}
	return v.String()
}
func (s *Service) topologyScenario(w http.ResponseWriter, r *http.Request) error {
	if r.PathValue("scenarioKey") == "fabric" {
		return s.networkScenario(w, r)
	}
	if r.PathValue("scenarioKey") == "provisioning" {
		return s.provisionScenario(w, r)
	}
	if r.PathValue("scenarioKey") != "topology" {
		return iam.Unavailable
	}
	p, d, e := queryScope(r)
	if e != nil {
		return e
	}
	permission := "kickoff.scenario.read"
	if r.Method != "GET" {
		permission = "kickoff.scenario.prepare"
	}
	if e = s.scope(r, s.IAM.Pool, p, d, permission); e != nil {
		return e
	}
	path := r.URL.Path
	if r.Method == "PATCH" {
		return s.patchTopology(w, r, p, d)
	}
	if strings.HasSuffix(path, "/validate") {
		return s.validateTopology(w, r, p, d)
	}
	v, e := s.loadTopology(r, p, d, nil)
	if e != nil {
		return e
	}
	if strings.HasSuffix(path, "/preparation") {
		version := v.Version
		if raw := r.URL.Query().Get("scenario_revision_id"); raw != "" {
			version, e = uuid.Parse(raw)
			if e != nil {
				return iam.Invalid
			}
		}
		var ids []uuid.UUID
		var views []string
		e = s.IAM.Pool.QueryRow(r.Context(), `SELECT asset_ids,view_scope FROM kickoff.scenario_topology_version WHERE scenario_id=$1 AND scenario_revision_id=$2`, v.ID, version).Scan(&ids, &views)
		if e != nil {
			return iam.Missing
		}
		after, limit, finger, e := pageCursor(r)
		if e != nil {
			return e
		}
		selected := []uuid.UUID{}
		for _, id := range ids {
			if id.String() > after {
				selected = append(selected, id)
			}
		}
		more := len(selected) > limit
		if more {
			selected = selected[:limit]
		}
		items := []map[string]any{}
		for _, id := range selected {
			items = append(items, map[string]any{"scenario_key": "topology", "asset_ids": []uuid.UUID{id}, "view_scope": views})
		}
		var next *string
		if more {
			value := base64.RawURLEncoding.EncodeToString([]byte(finger + ":" + selected[len(selected)-1].String()))
			next = &value
		}
		iam.JSON(w, 200, map[string]any{"scenario_revision_id": version, "items": items, "next_cursor": next, "has_more": more})
		return nil
	}
	if strings.HasSuffix(path, "/readiness/results") {
		id, e := uuid.Parse(r.URL.Query().Get("readiness_id"))
		if e != nil {
			return iam.Invalid
		}
		return s.page(w, r, `WITH tasks AS (
 SELECT i.payload,CASE WHEN c.payload->>'rule_revision' IN ('topology-preparation-v6','topology-preparation-v7') THEN
  CASE WHEN i.payload->>'rule_id' LIKE 'SOURCE_%' THEN '0:'
       WHEN i.payload->>'rule_id' IN ('MODEL_REQUIRED','RACK_GEOMETRY_REQUIRED','RACK_GEOMETRY_CONFLICT') THEN '1:'
       ELSE '2:' END ELSE '' END || i.result_id::text page_key
 FROM kickoff.scenario_topology_issue i JOIN kickoff.scenario_topology_check c USING(readiness_id)
 WHERE c.scenario_id=$1 AND c.readiness_id=$2 AND i.payload->>'rule_id'<>'PORT_SPECIFICATIONS_UNKNOWN'
) SELECT payload,page_key FROM tasks WHERE page_key>$3 ORDER BY page_key LIMIT $4`, v.ID, id)
	}
	if strings.HasSuffix(path, "/readiness") {
		if v.Readiness == nil {
			return iam.Missing
		}
		version, e := uuid.Parse(r.URL.Query().Get("scenario_revision_id"))
		if e != nil {
			return iam.Conflict
		}
		// 旧检查快照保留原样；读取时仅汇总当前规划阶段可处理的差额，
		// 防止历史 C07 提示继续成为人工任务/unknown 工作量。
		return s.one(w, r, `WITH latest AS (
 SELECT payload,readiness_id FROM kickoff.scenario_topology_check WHERE scenario_id=$1 AND scenario_revision_id=$2 ORDER BY created_at DESC LIMIT 1
), tasks AS (
 SELECT i.payload FROM kickoff.scenario_topology_issue i JOIN latest l USING(readiness_id) WHERE i.payload->>'rule_id'<>'PORT_SPECIFICATIONS_UNKNOWN'
), counts AS (
 SELECT count(*) FILTER(WHERE payload#>>'{preparation_context,input_state}' IS DISTINCT FROM 'contract_unavailable') total,
 count(*) FILTER(WHERE payload->>'severity' IN('error','critical') AND payload#>>'{preparation_context,input_state}' IS DISTINCT FROM 'contract_unavailable') blocking,
 count(*) FILTER(WHERE payload->>'severity'='warning' AND payload#>>'{preparation_context,input_state}' IS DISTINCT FROM 'contract_unavailable') warnings,
 jsonb_build_object('missing',count(*) FILTER(WHERE payload#>>'{preparation_context,input_state}'='missing'),
 'source_available',count(*) FILTER(WHERE payload#>>'{preparation_context,input_state}'='source_available'),
 'template_available',count(*) FILTER(WHERE payload#>>'{preparation_context,input_state}'='template_available'),
 'conflict',count(*) FILTER(WHERE payload#>>'{preparation_context,input_state}'='conflict'),
 'contract_unavailable',count(*) FILTER(WHERE payload#>>'{preparation_context,input_state}'='contract_unavailable')) summary FROM tasks
) SELECT latest.payload || jsonb_build_object('unknown_count',counts.total,'blocking_count',counts.blocking,'warning_count',counts.warnings,
 'gap_summary',counts.summary,'state',CASE WHEN counts.blocking>0 THEN 'blocked' WHEN counts.warnings>0 THEN 'needs_review' ELSE 'ready' END) FROM latest CROSS JOIN counts`, v.ID, version)
	}
	result := draftJSON(v, p, d)
	var summary map[string]any
	e = s.IAM.Pool.QueryRow(r.Context(), `WITH recognized AS MATERIALIZED (
 SELECT j.import_id FROM kickoff.project_mode mode JOIN kickoff.import_job j ON j.project_id=mode.project_id AND j.origin_mode=mode.mode
 WHERE mode.project_id=$2 AND mode.mode='source_import' AND j.tenant_id=$1
 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND j.state NOT IN('completed','cancelled')
 ORDER BY j.created_at DESC,j.import_id DESC LIMIT 1
)
SELECT jsonb_build_object(
 'pending_devices',count(*) FILTER(WHERE c.content->>'entity_type'='device' AND c.committed_at IS NULL),
 'pending_connections',count(*) FILTER(WHERE c.content->>'entity_type'='physical_connection' AND c.committed_at IS NULL),
 'conflicts',count(*) FILTER(WHERE c.change_kind='conflict' AND c.committed_at IS NULL))
FROM recognized JOIN kickoff.candidate c USING(import_id) WHERE c.review_state NOT IN('superseded','rejected')`, iam.Current(r).TenantID, p, d).Scan(&summary)
	if e != nil {
		return e
	}
	result["input_summary"] = summary
	iam.JSON(w, 200, result)
	return nil
}

type topologyPatch struct {
	Expected    int64 `json:"expected_revision"`
	Preparation struct {
		Key    string      `json:"scenario_key"`
		Assets []uuid.UUID `json:"asset_ids"`
		Views  []string    `json:"view_scope"`
	} `json:"preparation"`
	Remove []uuid.UUID `json:"remove_asset_ids"`
}

func (s *Service) patchTopology(w http.ResponseWriter, r *http.Request, p uuid.UUID, d *uuid.UUID) error {
	var in topologyPatch
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	raw, e := s.saveTopology(r, p, d, in)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, json.RawMessage(raw))
	return nil
}
func (s *Service) saveTopology(r *http.Request, p uuid.UUID, d *uuid.UUID, in topologyPatch) (json.RawMessage, error) {
	if in.Expected < 1 || in.Preparation.Key != "topology" || len(in.Preparation.Assets) > 200 || len(in.Remove) > 200 {
		return nil, iam.Invalid
	}
	allowed := map[string]bool{"global": true, "network_architecture": true, "physical_cabling": true, "link_tracing": true, "rack_detail": true}
	for _, v := range in.Preparation.Views {
		if !allowed[v] {
			return nil, iam.Invalid
		}
	}
	_, out, e := s.writeResponse(r, "topology_draft", map[string]any{"project_id": p, "deployment_id": d, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.String()+uuidText(d)); e != nil {
			return uuid.Nil, nil, e
		}
		v, e := s.loadTopology(r, p, d, tx)
		if e != nil {
			return v.ID, nil, e
		}
		if v.Revision != in.Expected {
			return v.ID, nil, iam.Conflict
		}
		members := map[uuid.UUID]bool{}
		for _, id := range v.Assets {
			members[id] = true
		}
		for _, id := range in.Preparation.Assets {
			if id == uuid.Nil {
				return v.ID, nil, iam.Invalid
			}
			members[id] = true
		}
		for _, id := range in.Remove {
			delete(members, id)
		}
		// Membership visibility is checked by the CMDB owner, not a client tenant ID.
		v.Assets = []uuid.UUID{}
		for id := range members {
			v.Assets = append(v.Assets, id)
		}
		sort.Slice(v.Assets, func(i, j int) bool { return v.Assets[i].String() < v.Assets[j].String() })
		if e = s.checkTopologyMembers(r, p, d, in.Preparation.Assets); e != nil {
			return v.ID, nil, e
		}
		if e = storeTopologyDraft(r, tx, p, d, &v, in.Preparation.Views); e != nil {
			return v.ID, nil, e
		}
		return v.ID, marsh(draftJSON(v, p, d)), nil
	})
	if e != nil {
		return nil, e
	}
	return out, nil
}

// Persist both the current draft and its immutable member/view version.
func storeTopologyDraft(r *http.Request, tx pgx.Tx, p uuid.UUID, d *uuid.UUID, v *topologyDraft, views []string) error {
	v.Version = uuid.New()
	v.Revision++
	v.State = "in_progress"
	v.CMDB = nil
	v.Readiness = nil
	v.Views = views
	if v.Views == nil {
		v.Views = []string{}
	}
	v.Updated = time.Now().UTC()
	_, e := tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_topology(scenario_id,tenant_id,project_id,deployment_id,revision,scenario_revision_id,asset_ids,view_scope,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(scenario_id) DO UPDATE SET revision=EXCLUDED.revision,scenario_revision_id=EXCLUDED.scenario_revision_id,asset_ids=EXCLUDED.asset_ids,view_scope=EXCLUDED.view_scope,state=EXCLUDED.state,cmdb_revision_id=NULL,readiness_id=NULL,updated_at=now()`, v.ID, iam.Current(r).TenantID, p, d, v.Revision, v.Version, v.Assets, v.Views, v.State)
	if e != nil {
		return e
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_topology_version(scenario_revision_id,scenario_id,asset_ids,view_scope) VALUES($1,$2,$3,$4)`, v.Version, v.ID, v.Assets, v.Views)
	return e
}

func (s *Service) checkTopologyMembers(r *http.Request, p uuid.UUID, d *uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	if s.CMDB == nil {
		return iam.Unavailable
	}
	// CMDB 的导入查询单批最多接收 200 个 ID，固定快照需要核对全部成员。
	const lookupLimit = 200
	for batch := range slices.Chunk(ids, lookupLimit) {
		inputs := make([]ports.ImportLookup, 0, len(batch))
		for _, id := range batch {
			inputs = append(inputs, ports.ImportLookup{ItemID: id.String(), AssetID: &id})
		}
		found, err := s.CMDB.LookupImports(r.Context(), *iam.Current(r), p, d, inputs)
		if err != nil {
			return err
		}
		matches := make(map[uuid.UUID]bool, len(batch))
		for _, item := range found {
			for _, asset := range item.Assets {
				if item.Assigned[asset.CiId] {
					matches[asset.CiId] = true
				}
			}
		}
		for _, id := range batch {
			if !matches[id] {
				return iam.Missing
			}
		}
	}
	return nil
}
func (s *Service) validateTopology(w http.ResponseWriter, r *http.Request, p uuid.UUID, d *uuid.UUID) error {
	var in k.KickoffValidateScenario
	if iam.Decode(r, &in) != nil || in.ExpectedRevision < 1 {
		return iam.Invalid
	}
	raw, e := s.calculateTopology(r, p, d, in)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, json.RawMessage(raw))
	return nil
}

// A supplement points at its parent revision. Follow that chain back to
// the actual import so the check does not collect other plans from the project.
func (s *Service) topologyRevisionImports(r *http.Request, manifest cm.CmdbRevisionManifest, adapter topologyPreparationFacts) ([]uuid.UUID, error) {
	refs := manifest.SourceRevisionIds
	for len(refs) > 0 {
		ids := make([]uuid.UUID, 0, len(refs))
		for _, ref := range refs {
			if id, err := uuid.Parse(ref); err == nil {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			break
		}
		var imports []uuid.UUID
		err := s.IAM.Pool.QueryRow(r.Context(), `SELECT array_agg(import_id) FROM kickoff.import_job
 WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND import_id=ANY($4::uuid[])`,
			iam.Current(r).TenantID, manifest.ProjectId, manifest.DeploymentId, ids).Scan(&imports)
		if err != nil || len(imports) > 0 {
			return imports, err
		}
		if len(ids) != 1 {
			break
		}
		parent, err := adapter.ReadRevision(r.Context(), *iam.Current(r), ids[0])
		if err != nil {
			var failure *iam.Failure
			if errors.As(err, &failure) && failure.Status == http.StatusNotFound {
				break
			}
			return nil, err
		}
		if parent.ProjectId != manifest.ProjectId || !sameUUID(parent.DeploymentId, manifest.DeploymentId) || !parent.KnownAt.Before(manifest.KnownAt) {
			break
		}
		manifest = parent
		refs = manifest.SourceRevisionIds
	}
	return nil, nil
}

func (s *Service) calculateTopology(r *http.Request, p uuid.UUID, d *uuid.UUID, in k.KickoffValidateScenario) (json.RawMessage, error) {
	adapter, ok := s.CMDB.(topologyPreparationFacts)
	if !ok {
		return nil, iam.Unavailable
	}
	manifest, e := adapter.ReadRevision(r.Context(), *iam.Current(r), in.CmdbRevisionId)
	if e != nil {
		return nil, e
	}
	if manifest.ProjectId != p || !sameUUID(manifest.DeploymentId, d) {
		return nil, iam.Missing
	}
	_, raw, e := s.writeResponse(r, "topology_validate", map[string]any{"project_id": p, "deployment_id": d, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		v, e := s.loadTopology(r, p, d, tx)
		if e != nil {
			return v.ID, nil, e
		}
		if v.Revision != in.ExpectedRevision || v.State == "not_started" {
			return v.ID, nil, iam.Conflict
		}
		issues, e := adapter.CheckTopologyPreparation(r.Context(), *iam.Current(r), in.CmdbRevisionId, v.Assets, v.Views)
		if e != nil {
			return v.ID, nil, e
		}
		if len(v.Views) == 0 {
			return v.ID, nil, iam.Invalid
		}
		id := uuid.New()
		imports, err := s.topologyRevisionImports(r, manifest, adapter)
		if err != nil {
			return id, nil, err
		}
		contexts, err := s.topologyGapContexts(r, p, d, in.CmdbRevisionId, v.Assets, v.Views, &issues, manifest.KnownAt, imports)
		if err != nil {
			return id, nil, err
		}
		blocking, warnings, unknown := 0, 0, 0
		summary := map[string]int{"missing": 0, "source_available": 0, "template_available": 0, "conflict": 0, "contract_unavailable": 0}
		for index, entry := range contexts {
			c := entry["preparation_context"].(map[string]any)
			inputState := c["input_state"].(string)
			summary[inputState]++
			if inputState == "contract_unavailable" {
				continue
			}
			unknown++
			if issues[index].Severity == "error" || issues[index].Severity == "critical" {
				blocking++
			} else if issues[index].Severity == "warning" {
				warnings++
			}
		}
		state := "ready"
		if blocking > 0 {
			state = "blocked"
		} else if warnings > 0 {
			state = "needs_review"
		}
		payload := map[string]any{"gap_summary": summary, "readiness_id": id, "scope": map[string]any{"project_id": p, "deployment_id": d}, "scenario_key": "topology", "scenario_revision_id": v.Version, "cmdb_revision_id": in.CmdbRevisionId, "rule_revision": "topology-preparation-v7", "state": state, "blocking_count": blocking, "warning_count": warnings, "unknown_count": unknown, "calculated_at": time.Now().UTC(), "source_revision_ids": manifest.SourceRevisionIds, "dependency_release_ids": []uuid.UUID{}}
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_topology_check(readiness_id,scenario_id,scenario_revision_id,cmdb_revision_id,payload) VALUES($1,$2,$3,$4,$5)`, id, v.ID, v.Version, in.CmdbRevisionId, marsh(payload))
		if e != nil {
			return id, nil, e
		}

		if len(issues) > 0 {
			records := make([][]any, 0, len(issues))
			for index, issue := range issues {
				records = append(records, []any{id, issue.ResultId, marsh(contexts[index])})
			}
			if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"kickoff", "scenario_topology_issue"}, []string{"readiness_id", "result_id", "payload"}, pgx.CopyFromRows(records)); e != nil {
				return id, nil, e
			}
		}

		_, e = tx.Exec(r.Context(), `UPDATE kickoff.scenario_topology SET readiness_id=$2,cmdb_revision_id=$3,state=$4,revision=revision+1,updated_at=now() WHERE scenario_id=$1`, v.ID, id, in.CmdbRevisionId, state)
		return id, marsh(payload), e
	})
	if e != nil {
		return nil, e
	}
	return raw, nil
}
