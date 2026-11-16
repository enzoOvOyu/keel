package cmdb

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
)

func (s *Service) assetRelationships(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	if _, e = s.authorize(r, s.IAM.Pool, id, "cmdb.assets.read"); e != nil {
		return e
	}
	if _, e = s.asset(r, s.IAM.Pool, id); e != nil {
		return e
	}
	r.SetPathValue("ciId", id.String())
	return s.hardwareRelationships(w, r)
}

// 校验与提交共用规则；预检不承诺后续提交成功，提交持锁后重新读取稳定规划键。
func (s *Service) planningBatch(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbPlanningBatch
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if in.ProjectId == uuid.Nil || len(in.Items) == 0 || len(in.Items) > 200 {
		return iam.Invalid
	}
	seen := map[string]bool{}
	for _, v := range in.Items {
		if strings.TrimSpace(v.ItemId) == "" || len(v.ItemId) > 200 || seen[v.ItemId] {
			return iam.Invalid
		}
		seen[v.ItemId] = true
	}
	principal := iam.Current(r)
	iam.EngineeringAudit(r, &in.ProjectId, in.DeploymentId)
	authorize := func(tx pgx.Tx, _ uuid.UUID) error {
		return s.Projects.CheckEngineeringScope(r.Context(), tx, principal, in.ProjectId, in.DeploymentId, "cmdb.assets.create", true)
	}
	evaluate := func(tx pgx.Tx) (contract.CmdbPlanningValidation, []bool, error) {
		return s.evaluatePlanning(r.Context(), tx, principal, &in, !strings.HasSuffix(r.URL.Path, "/validate"), "manual")
	}
	if strings.HasSuffix(r.URL.Path, "/validate") {
		tx, e := s.IAM.Pool.Begin(r.Context())
		if e != nil {
			return e
		}
		defer tx.Rollback(r.Context())
		if e = authorize(tx, uuid.Nil); e != nil {
			return e
		}
		out, _, e := evaluate(tx)
		if e != nil {
			return e
		}
		iam.JSON(w, 200, out)
		return nil
	}
	// 重放还检查原成功对象，避免归属/授权变更后泄露旧回执。
	replay := func(tx pgx.Tx, id uuid.UUID) error {
		if e := authorize(tx, id); e != nil {
			return e
		}
		var raw []byte
		if e := tx.QueryRow(r.Context(), `SELECT response FROM cmdb.command_receipt WHERE tenant_id=$1 AND actor_id=$2 AND operation='cmdb.planning.create' AND resource_id=$3`, principal.TenantID, principal.UserID, id).Scan(&raw); e != nil {
			return e
		}
		var stored contract.CmdbPlanningBatchResult
		if e := json.Unmarshal(raw, &stored); e != nil {
			return e
		}
		for _, item := range stored.Result.Items {
			if item.ResultRef != nil {
				if _, e := s.authorize(r, tx, *item.ResultRef, "cmdb.assets.create"); e != nil {
					return e
				}
			}
		}
		return nil
	}
	result, e := s.command(r, "cmdb.planning.create", in, replay, func(tx pgx.Tx) (commandResult, error) {
		if e := authorize(tx, uuid.Nil); e != nil {
			return commandResult{}, e
		}
		validation, ok, e := evaluate(tx)
		if e != nil {
			return commandResult{}, e
		}
		out, e := s.applyPlanning(r.Context(), tx, principal, in, validation, ok)
		if e != nil {
			return commandResult{}, e
		}
		body, e := json.Marshal(out)
		return commandResult{ID: out.Result.BatchId, Status: 200, Body: body}, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, json.RawMessage(result.Body))
	return nil
}

func (s *Service) evaluatePlanning(ctx context.Context, tx pgx.Tx, principal *iam.Principal, in *contract.CmdbPlanningBatch, lock bool, source string) (contract.CmdbPlanningValidation, []bool, error) {
	out := contract.CmdbPlanningValidation{RuleRevision: "cmdb-planning-v1", Results: []contract.CmdbPlanningRuleResult{}}
	ok := make([]bool, len(in.Items))
	keys := []string{}
	counts := map[string]int{}
	for _, v := range in.Items {
		if v.Asset.PlannedAssetKey != nil {
			k := strings.TrimSpace(*v.Asset.PlannedAssetKey)
			keys = append(keys, k)
			counts[k]++
		}
	}
	// 锁定顺序一致；不同批次重用相同项目规划键也不能重复建 CI。
	if lock {
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1||k,0)) FROM (SELECT DISTINCT unnest($2::text[]) k ORDER BY k) q`, principal.TenantID.String()+in.ProjectId.String(), keys); e != nil {
			return out, nil, e
		}
	}
	rows, e := tx.Query(ctx, `SELECT planned_asset_key FROM cmdb.pending_asset_access WHERE tenant_id=$1 AND authorization_project_id=$2 AND planned_asset_key=ANY($3::text[])`, principal.TenantID, in.ProjectId, keys)
	if e != nil {
		return out, nil, e
	}
	existing := map[string]bool{}
	for rows.Next() {
		var k string
		if e = rows.Scan(&k); e != nil {
			rows.Close()
			return out, nil, e
		}
		existing[k] = true
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, nil, e
	}
	parents := []uuid.UUID{}
	for _, v := range in.Items {
		if v.Asset.ParentAssetId != nil {
			parents = append(parents, *v.Asset.ParentAssetId)
		}
	}
	allowedParents := map[uuid.UUID]bool{}
	if len(parents) > 0 {
		rows, e := tx.Query(ctx, `SELECT ci_id FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND project_id=$2 AND ci_id=ANY($3::uuid[]) AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()`, principal.TenantID, in.ProjectId, parents)
		if e != nil {
			return out, nil, e
		}
		for rows.Next() {
			var id uuid.UUID
			if e := rows.Scan(&id); e != nil {
				rows.Close()
				return out, nil, e
			}
			allowedParents[id] = true
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, nil, e
		}
	}
	for i := range in.Items {
		v := &in.Items[i]
		rule, field, message := "PLAN-CREATE-001", "asset", "Planning creation rules passed"
		e := validatePlanningAssetSource(&v.Asset, source)
		if e == nil && v.Asset.ParentAssetId != nil && !allowedParents[*v.Asset.ParentAssetId] {
			e = failure(422, "ASSEMBLY_PARENT_SCOPE_MISMATCH", "Assembly parent must belong to this project")
		}
		if e != nil {
			message = e.Error()
		} else if v.Asset.PlannedAssetKey == nil || strings.TrimSpace(*v.Asset.PlannedAssetKey) == "" {
			e = iam.Invalid
			rule = "ASSET-003"
			field = "asset.planned_asset_key"
			message = "A stable planning key is required for batch creation"
		} else {
			k := strings.TrimSpace(*v.Asset.PlannedAssetKey)
			v.Asset.PlannedAssetKey = &k
			if counts[k] > 1 || existing[k] {
				e = iam.Invalid
				rule = "ASSET-001"
				field = "asset.planned_asset_key"
				message = "Planning key already exists in this project or is repeated in this batch"
			}
		}
		if e == nil {
			for _, p := range v.Asset.Provenance {
				if p.AuthorityPolicyRevision != authorityRevision {
					e = iam.Invalid
					rule = "AUTHORITY-001"
					field = "asset.provenance"
					message = "Refresh the authority policy before committing"
					break
				}
			}
		}
		entry := contract.CmdbPlanningRuleResult{ItemId: v.ItemId, RuleId: rule, EntityType: "asset", FieldPath: field, Severity: "info", Status: "pass", Message: message, EvidenceRefs: []string{}, BlocksScenario: []contract.CmdbPlanningRuleResultBlocksScenario{}}
		for _, p := range v.Asset.Provenance {
			entry.EvidenceRefs = append(entry.EvidenceRefs, p.EvidenceRef)
		}
		if e != nil {
			entry.Status = "fail"
			entry.Severity = "error"
			entry.BlocksScenario = []contract.CmdbPlanningRuleResultBlocksScenario{"topology", "fabric", "provisioning"}
			out.InvalidCount++
		} else {
			ok[i] = true
			out.ValidCount++
		}
		out.Results = append(out.Results, entry)
	}
	return out, ok, nil
}

func (s *Service) applyPlanning(ctx context.Context, tx pgx.Tx, principal *iam.Principal, in contract.CmdbPlanningBatch, validation contract.CmdbPlanningValidation, ok []bool) (contract.CmdbPlanningBatchResult, error) {
	out := contract.CmdbPlanningBatchResult{Validation: validation, Result: contract.CmdbBulkResult{BatchId: uuid.New(), AcceptedCount: len(in.Items), Items: []contract.CmdbBulkItemResult{}}}
	_, e := tx.Exec(ctx, `CREATE TEMP TABLE IF NOT EXISTS planning_stage(ci_id uuid,asset_type text,display_name text,device_subtype text,planned_asset_key text,provenance jsonb,parent_asset_id uuid,assembly_template_path text) ON COMMIT DROP; TRUNCATE planning_stage`)
	if e != nil {
		return contract.CmdbPlanningBatchResult{}, e
	}
	data := [][]any{}
	for i, v := range in.Items {
		entry := contract.CmdbBulkItemResult{ItemId: v.ItemId, Status: "failed"}
		if ok[i] {
			id := uuid.New()
			entry.Status = "succeeded"
			entry.ResultRef = &id
			out.Result.SucceededCount++
			prov, _ := json.Marshal(v.Asset.Provenance)
			data = append(data, []any{id, v.Asset.AssetType, v.Asset.DisplayName, v.Asset.DeviceSubtype, *v.Asset.PlannedAssetKey, prov, v.Asset.ParentAssetId, v.Asset.AssemblyTemplatePath})
		} else {
			out.Result.FailedCount++
			code := validation.Results[i].RuleId
			entry.ErrorCode = &code
			message := validation.Results[i].Message
			entry.Message = &message
		}
		out.Result.Items = append(out.Result.Items, entry)
	}
	if len(data) > 0 {
		if _, e = tx.CopyFrom(ctx, pgx.Identifier{"planning_stage"}, []string{"ci_id", "asset_type", "display_name", "device_subtype", "planned_asset_key", "provenance", "parent_asset_id", "assembly_template_path"}, pgx.CopyFromRows(data)); e != nil {
			return contract.CmdbPlanningBatchResult{}, e
		}
		queries := []string{
			`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name,lifecycle_state) SELECT ci_id,$1,asset_type,display_name,'planned' FROM planning_stage`,
			`INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,device_subtype,fact_state,planned_asset_key,provenance,parent_asset_id,assembly_template_path) SELECT ci_id,$1,asset_type,device_subtype,'planned',planned_asset_key,provenance,parent_asset_id,assembly_template_path FROM planning_stage`,
			`INSERT INTO cmdb.pending_asset_access(tenant_id,ci_id,creator_id,authorization_project_id,authorization_deployment_id,planned_asset_key) SELECT $1,ci_id,$2,$3,$4,planned_asset_key FROM planning_stage`,
			`INSERT INTO cmdb.asset_version(tenant_id,ci_id,revision,ci_type,display_name,lifecycle_state,asset_type,device_subtype,fact_state,planned_asset_key,provenance,attributes,created_at,updated_at,parent_asset_id,assembly_template_path) SELECT c.tenant_id,c.ci_id,c.revision,c.ci_type,c.display_name,c.lifecycle_state,a.asset_type,a.device_subtype,a.fact_state,a.planned_asset_key,a.provenance,a.attributes,c.created_at,c.updated_at,a.parent_asset_id,a.assembly_template_path FROM cmdb.ci c JOIN cmdb.asset a USING(tenant_id,ci_id) JOIN planning_stage p USING(ci_id)`,
			`WITH events AS(INSERT INTO cmdb.ci_change_event(event_id,tenant_id,ci_id,aggregate_revision,event_type,changed_fields,actor_id) SELECT gen_random_uuid(),$1,ci_id,1,'AssetCreated',ARRAY['display_name','asset_type','fact_state'],$2 FROM planning_stage RETURNING *) INSERT INTO integration.outbox_event(event_id,tenant_id,aggregate_ci_id,aggregate_revision,event_type) SELECT event_id,tenant_id,ci_id,aggregate_revision,event_type FROM events`,
		}
		args := [][]any{{principal.TenantID}, {principal.TenantID}, {principal.TenantID, principal.UserID, in.ProjectId, in.DeploymentId}, {}, {principal.TenantID, principal.UserID}}
		for i, q := range queries {
			if _, e = tx.Exec(ctx, q, args[i]...); e != nil {
				return contract.CmdbPlanningBatchResult{}, e
			}
		}
	}
	return out, nil
}
