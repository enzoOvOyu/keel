package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
	"keel/services/api/internal/platform/database"
)

type reviewCandidate struct {
	Enrichment                      json.RawMessage
	TemplateModel                   *uuid.UUID
	Generation                      *uuid.UUID
	Identity                        *cm.CmdbIdentityKey
	Plan                            *ports.ImportRelationPlan
	Choices                         []map[string]any
	ID, ImportID, SourceID, ChunkID uuid.UUID
	Revision                        int64
	State, Kind, Issue, Risk        string
	Content                         map[string]any
	Resolution                      map[string]any
	Target, Model                   *uuid.UUID
	TargetRevision                  *int64
	PlanningKey                     string
	Diff                            []map[string]any
	Rules                           []map[string]any
	Decision                        *uuid.UUID
	Committed                       bool
}

const reviewColumns = `candidate_id,import_id,source_document_id,chunk_id,revision,review_state,change_kind,issue_type,risk,content,resolution,target_ci_id,model_revision_id,target_revision,coalesce(planning_key,''),identity_plan,domain_plan,diff,choices,rule_results,decision_id,committed_at IS NOT NULL,model_enrichment,planning_generation_id`

func scanReview(row pgx.Row) (v reviewCandidate, e error) {
	e = row.Scan(&v.ID, &v.ImportID, &v.SourceID, &v.ChunkID, &v.Revision, &v.State, &v.Kind, &v.Issue, &v.Risk, &v.Content, &v.Resolution, &v.Target, &v.Model, &v.TargetRevision, &v.PlanningKey, &v.Identity, &v.Plan, &v.Diff, &v.Choices, &v.Rules, &v.Decision, &v.Committed, &v.Enrichment, &v.Generation)
	return
}
func textField(attrs map[string]any, key string) string {
	v, _ := attrs[key].(string)
	return strings.TrimSpace(v)
}
func idField(attrs map[string]any, key string) *uuid.UUID {
	v, e := uuid.Parse(textField(attrs, key))
	if e != nil || v == uuid.Nil {
		return nil
	}
	return &v
}
func attributes(v reviewCandidate) map[string]any {
	a, _ := v.Content["attributes"].(map[string]any)
	if a == nil {
		return map[string]any{}
	}
	return a
}
func candidateEvidence(v reviewCandidate) []uuid.UUID {
	out := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	fields, _ := v.Content["field_evidence"].([]any)
	for _, raw := range fields {
		f, _ := raw.(map[string]any)
		if id := idField(f, "project_evidence_ref"); id != nil && !seen[*id] {
			out = append(out, *id)
			seen[*id] = true
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}
func (v *reviewCandidate) issue(code, message, field string) {
	v.State = "needs_input"
	v.Issue = code
	v.Rules = append(v.Rules, map[string]any{"result_id": uuid.NewSHA1(v.ID, []byte(code+field)), "rule_id": code, "rule_revision": "kickoff-resolve-v1", "entity_ref": v.ID.String(), "field_path": field, "status": "unknown", "severity": "error", "message": message, "evidence_refs": candidateEvidence(*v), "blocks_scenarios": []string{"topology", "fabric", "provisioning"}, "conflict_refs": []uuid.UUID{}})
}
func planningKey(project uuid.UUID, a map[string]any) string {
	return planningDeviceIdentity(project, textField(a, "asset_type"), textField(a, "display_name"))
}

func planningDeviceIdentity(project uuid.UUID, kind, key string) string {
	sum := sha256.Sum256([]byte(project.String() + "\x00" + kind + "\x00" + key))
	return "kickoff:" + hex.EncodeToString(sum[:])
}

func rackPlanningKey(project uuid.UUID, resource string) string {
	return planningKey(project, map[string]any{"asset_type": "rack", "display_name": resource})
}

const importResolutionBatchSize = 200

func (s *Service) resolveCandidates(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, vs []reviewCandidate) error {
	return s.resolveCandidatesWithInventory(ctx, s.IAM.Pool, p, project, dep, vs)
}

func (s *Service) resolveCandidatesWithInventory(ctx context.Context, db database.DBTX, p iam.Principal, project uuid.UUID, dep *uuid.UUID, vs []reviewCandidate) error {
	if s.CMDB == nil {
		return iam.Unavailable
	}
	inputs := make([]ports.ImportLookup, 0, len(vs))
	for i := range vs {
		v := &vs[i]
		if textField(v.Content, "entity_type") != "device" {
			continue
		}
		a := attributes(*v)
		v.PlanningKey = planningKey(project, a)
		name, rackResource := textField(a, "display_name"), ""
		if v.Generation != nil {
			if key := textField(v.Content, "planning_device_key"); key != "" {
				v.PlanningKey = planningDeviceIdentity(project, textField(a, "asset_type"), key)
			}
		}
		if v.Generation != nil && textField(a, "asset_type") == "rack" {
			fields, _ := a["engineering"].(map[string]any)
			rackResource = textField(fields, "location.rack_resource_key")
			if rackResource != "" {
				v.PlanningKey = rackPlanningKey(project, rackResource)
				name = ""
			}
		}
		target := idField(v.Resolution, "target_ci_id")
		if target == nil {
			target = idField(a, "asset_id")
		}
		inputs = append(inputs, ports.ImportLookup{ItemID: v.ID.String(), Name: name, RackResourceKey: rackResource, AssetType: textField(a, "asset_type"), AssetSubtype: textField(a, "device_subtype"), Serial: textField(a, "serial_number"), Manufacturer: textField(a, "manufacturer"), ModelName: textField(a, "model_name"), ModelRevisionID: idField(v.Resolution, "model_revision_id"), AssetID: target, PlanningKey: v.PlanningKey})
	}
	var e error
	byID := make(map[string]ports.ImportMatch, len(inputs))
	for batch := range slices.Chunk(inputs, importResolutionBatchSize) {
		matches, err := s.CMDB.LookupImports(ctx, p, project, dep, batch)
		if err != nil {
			return err
		}
		for _, m := range matches {
			byID[m.ItemID] = m
		}
	}

	duplicates := map[uuid.UUID]bool{}
	if len(inputs) > 0 {
		raw, _ := json.Marshal(inputs)
		rows, err := s.IAM.Pool.Query(ctx, `SELECT i.item_id FROM jsonb_to_recordset($2::jsonb) AS i(item_id uuid,name text,asset_type text) JOIN kickoff.candidate c ON c.import_id=$1 AND c.content->>'entity_type'='device' AND c.content->'attributes'->>'display_name'=i.name AND c.content->'attributes'->>'asset_type'=i.asset_type AND c.review_state NOT IN('rejected','superseded') AND c.committed_at IS NULL GROUP BY i.item_id HAVING count(*)>1`, vs[0].ImportID, raw)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id uuid.UUID
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			duplicates[id] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	relationInputs := []ports.ImportRelationQuery{}
	for _, v := range vs {
		entity := textField(v.Content, "entity_type")
		if entity != "asset_assembly" && entity != "rack_placement" && entity != "physical_connection" && entity != "port" && entity != "interface" {
			continue
		}
		a := attributes(v)
		start, _ := a["u_start"].(float64)
		height, _ := a["u_height"].(float64)
		relationInputs = append(relationInputs, ports.ImportRelationQuery{ItemID: v.ID.String(), Kind: entity, AssetName: textField(a, "display_name"), AssetID: idField(a, "asset_id"), RackName: textField(a, "rack_name"), RackID: idField(a, "rack_id"), UStart: start, UHeight: height, MountingFace: textField(a, "mounting_face"), EndpointA: textField(a, "endpoint_a"), EndpointB: textField(a, "endpoint_b")})
		q := &relationInputs[len(relationInputs)-1]
		q.GeneratedPlanning = v.Generation != nil
		if entity == "physical_connection" {
			q.SourceEndpointOwners = [2]string{textField(a, "endpoint_a_device"), textField(a, "endpoint_b_device")}
			if v.Generation == nil {
				q.EndpointAScope = sourceEndpointScope(v, "endpoint_a")
				q.EndpointBScope = sourceEndpointScope(v, "endpoint_b")
			}
		}
		q.Action = textField(a, "relationship_action")
		q.ParentName = textField(a, "parent_asset_name")
		if v.Generation != nil && (entity == "rack_placement" || entity == "asset_assembly") {
			fields, _ := a["engineering"].(map[string]any)
			if resource := textField(fields, "location.rack_resource_key"); resource != "" {
				q.RackResourceKey = resource
				q.RackPlanningKey = rackPlanningKey(project, resource)
			}
		}
		q.AssemblyTemplatePath = textField(a, "assembly_template_path")
		q.EndpointName = textField(a, "port_name")
		if entity == "interface" {
			q.EndpointName = textField(a, "interface_name")
			if port := textField(a, "port_name"); v.Generation == nil && port != "" {
				owner := q.AssetName
				if q.AssetID != nil {
					owner = q.AssetID.String()
				}
				q.EndpointA = owner + "/" + port
			}
		}
		if entity == "port" && v.Generation != nil {
			if fields, ok := a["engineering"].(map[string]any); ok {
				q.PortPlanning = plannedPortTopology(fields)
			}
		}
		q.PortKind = textField(a, "port_kind")
		q.InterfaceKind = textField(a, "interface_kind")
		q.NetworkPurpose = textField(a, "network_purpose")
		if mac := textField(a, "mac"); mac != "" {
			q.MAC = &mac
		}
		if speeds, ok := a["supported_speed_bps"].([]any); ok {
			q.SupportedSpeeds = []int{}
			for _, value := range speeds {
				if n, ok := value.(float64); ok && n >= 0 && n == float64(int(n)) {
					q.SupportedSpeeds = append(q.SupportedSpeeds, int(n))
				} else {
					q.SupportedSpeeds = nil
					break
				}
			}
		}

	}
	relationPlans := map[string]ports.ImportRelationPlan{}
	if len(relationInputs) > 0 {
		adapter, ok := s.CMDB.(ports.CMDBImportRelations)
		if !ok {
			return iam.Unavailable
		}
		byCandidate, byName, err := sourceConnectionOwners(ctx, db, vs)
		if err != nil {
			return err
		}
		queries := map[string]*ports.ImportRelationQuery{}
		for i := range relationInputs {
			queries[relationInputs[i].ItemID] = &relationInputs[i]
		}
		proposed := map[uuid.UUID][2]ports.SourceEndpoint{}
		for _, v := range vs {
			if planSourceConnection(v) {
				proposed[v.ID] = matchingSourceConnection(v, queries[v.ID.String()], byCandidate, byName)
			}
		}
		lookup := relationInputs[:0]
		for _, q := range relationInputs {
			if q.Kind == "physical_connection" && q.EndpointA == "" && q.EndpointB == "" && (q.Action == "" || q.Action == "add") {
				relationPlans[q.ItemID] = ports.ImportRelationPlan{Action: q.Action, Issue: "CONNECTION_ENDPOINTS_REQUIRED", Summary: "Identify both source endpoints", Revisions: map[string]int64{}}
				continue
			}
			lookup = append(lookup, q)
		}
		if e = s.resolveSourceEndpointAliases(ctx, p, project, dep, lookup, vs); e != nil {
			return e
		}
		for batch := range slices.Chunk(lookup, importResolutionBatchSize) {
			plans, err := adapter.PlanImportRelations(ctx, p, project, dep, batch)
			if err != nil {
				return err
			}
			for id, plan := range plans {
				relationPlans[id] = plan
			}
		}
		for _, v := range vs {
			if endpoints, ok := proposed[v.ID]; ok {
				relationPlans[v.ID.String()] = combineSourceConnection(v, relationPlans[v.ID.String()], endpoints)
			}
		}
		if e = s.linkPlanningInterfaces(ctx, p, project, dep, vs, relationPlans); e != nil {
			return e
		}
	}
	activeSourceConflicts, err := activeSourceConnectionConflicts(ctx, db, vs)
	if err != nil {
		return err
	}
	for i := range vs {
		v := &vs[i]
		a := attributes(*v)
		match := byID[v.ID.String()]
		v.Rules = []map[string]any{}
		v.Diff = []map[string]any{}
		v.Choices = []map[string]any{}
		for _, asset := range match.Assets {
			v.Choices = append(v.Choices, map[string]any{"id": asset.CiId, "kind": "asset", "display_name": asset.DisplayName, "description": asset.AssetType})
		}
		for _, id := range match.Models {
			v.Choices = append(v.Choices, map[string]any{"id": id, "kind": "model_revision", "display_name": match.ModelNames[id.String()], "description": "published"})
		}
		v.Target = nil
		v.TargetRevision = nil
		v.Model = nil
		v.Kind = "unresolved"
		v.State = "suggested"
		v.Issue = "ready_to_create"
		v.Risk = "low"
		// Optional unmapped columns and informational extraction warnings do not
		// invalidate independently evidenced fields. Domain conflicts below still block.
		entity := textField(v.Content, "entity_type")
		if auxiliaryContext(*v) {
			v.Plan = nil
			v.State = "needs_input"
			v.Kind = "no_change"
			v.Issue = "SOURCE_CONTEXT_REFERENCE"
			if textField(attributes(*v), "source_filter_reason") != "" {
				v.Issue = filteredAuxiliaryIssue
			}
			v.Rules = []map[string]any{}
			continue
		}
		if entity == "physical_connection" {
			if code, message := workbookConnectionIssue(*v, activeSourceConflicts); code != "" {
				v.Plan = nil
				v.Kind = "conflict"
				v.Risk = "high"
				v.issue(code, message, "relationships")
				continue
			}
		}
		if plan, ok := relationPlans[v.ID.String()]; ok {
			v.Plan = &plan
			v.Kind = "relationship_add"
			if plan.Action == "remove" {
				v.Kind = "relationship_remove"
			}
			if plan.NoChangeCIID != nil {
				v.Kind = "no_change"
			}
			v.Risk = "high"
			if plan.Issue != "" {
				v.issue(plan.Issue, plan.Summary, "relationships")
			} else {
				v.Issue = "ready_to_relate"
				v.Diff = append(v.Diff, map[string]any{"field_path": "relationships", "old_value": plan.Previous, "proposed_value": plan.Summary, "fact_state": "planned", "evidence_refs": candidateEvidence(*v)})
			}
			continue
		}
		if entity != "device" {
			if entity == "unresolved" {
				v.issue("SOURCE_MAPPING_UNRESOLVED", "A populated source region still needs an engineering field mapping. Review the original cells and column headers.", "entity_type")
			} else if entity == "component" {
				v.issue("EXPECTED_MODEL_TEMPLATE_REQUIRED", "BOM components and slots must be reviewed in a model revision and generated by binding that revision; physical hardware requires authorized observation evidence", "model_revision_id")
			} else {
				v.issue("SCENARIO_INPUT_REQUIRED", "Retain this evidence for its scenario preparation; it cannot be written as an asset fact", "entity_type")
			}
			continue
		}
		// 配置匹配独立于设备身份完整度；缺设备名称或证据仍不能采用，但可先保存确定的型号。
		if len(match.Models) == 1 && (textField(a, "model_name") != "" || idField(v.Resolution, "model_revision_id") != nil) {
			v.Model = &match.Models[0]
			v.TemplateModel = v.Model
		}
		if textField(a, "display_name") == "" || textField(a, "asset_type") == "" {
			v.issue("ASSET_FIELDS_REQUIRED", "Asset name and device category are required", "display_name")
			continue
		}
		if len(candidateEvidence(*v)) == 0 {
			v.issue("EVIDENCE_REQUIRED", "Project source evidence is required", "field_evidence")
			continue
		}
		v.Kind = "create"
		selected := idField(v.Resolution, "target_ci_id")
		if selected == nil && len(match.Assets) == 1 && match.Assets[0].AssetType == textField(a, "asset_type") {
			selected = &match.Assets[0].CiId
		}
		if selected != nil {
			for _, asset := range match.Assets {
				if asset.CiId == *selected {
					v.Target = selected
					revision := int64(asset.Revision)
					v.TargetRevision = &revision
					v.Kind = "bind"
					if asset.AssetType != textField(a, "asset_type") {
						v.issue("CATEGORY_CONFLICT", "The selected asset has a different device category", "asset_type")
					}
					for _, field := range []string{"display_name", "asset_type"} {
						old := asset.DisplayName
						if field == "asset_type" {
							old = asset.AssetType
						}
						v.Diff = append(v.Diff, map[string]any{"field_path": field, "old_value": old, "proposed_value": a[field], "fact_state": string(asset.FactState), "evidence_refs": candidateEvidence(*v)})
					}
					if asset.DisplayName != textField(a, "display_name") {
						v.Kind = "update"
						v.Risk = "high"
					}
				}
			}
			if v.Target == nil {
				v.issue("TARGET_UNAVAILABLE", "Selected CI is unavailable in the current authorized scope", "asset_id")
			}
		} else if len(match.Assets) > 0 {
			v.Kind = "conflict"
			if len(match.Assets) > 1 {
				v.Kind = "duplicate"
			}
			v.Risk = "high"
			v.issue("IDENTITY_REVIEW_REQUIRED", "An existing asset may match; explicitly select its stable CI identity", "asset_id")
		}
		if v.Target == nil && len(match.Assets) == 0 && duplicates[v.ID] {
			v.Kind = "duplicate"
			v.Risk = "high"
			v.issue("DUPLICATE_PLANNED_IDENTITY", "Multiple source records propose the same planned identity; reject redundant proposals or correct their names before approval", "display_name")
		}
		var existingModel *uuid.UUID
		if v.Target != nil {
			for _, asset := range match.Assets {
				if asset.CiId == *v.Target {
					existingModel = asset.ModelRevisionId
					break
				}
			}
		}
		explicitModel := idField(v.Resolution, "model_revision_id")
		modelRequested := textField(a, "model_name") != "" || explicitModel != nil
		// 型号关联表示有效配置；是否需要写入由差异判断，不能用清空关联来表示无变化。
		if existingModel != nil && explicitModel == nil {
			v.Model = existingModel
		} else if modelRequested {
			if len(match.Models) == 1 {
				v.Model = &match.Models[0]
			} else {
				code, message := "MODEL_CATALOG_NOTICE", "型号尚未唯一匹配，保留来源型号信息；不影响采用，可在后续补录时关联配置。"
				if explicitModel != nil {
					code, message = "MODEL_CONFIGURATION_UNAVAILABLE", "所选型号配置当前不可用，保留已确认的来源信息，不阻断入库。"
				}
				v.Rules = append(v.Rules, map[string]any{"result_id": uuid.NewSHA1(v.ID, []byte(code)), "rule_id": code, "rule_revision": "kickoff-resolve-v1", "entity_ref": v.ID.String(), "field_path": "model_revision_id", "status": "unknown", "severity": "info", "message": message, "evidence_refs": candidateEvidence(*v), "blocks_scenarios": []string{}, "conflict_refs": []string{}})
				v.Model = existingModel
			}
		}

		v.Identity = nil
		if sn := textField(a, "serial_number"); sn != "" {
			if match.ManufacturerID == nil {
				// The planned name can be adopted independently. An unscoped SN
				// remains source evidence until its manufacturer is established.
				v.Rules = append(v.Rules, map[string]any{"result_id": uuid.NewSHA1(v.ID, []byte("SOURCE_SERIAL_UNSCOPED")), "rule_id": "SOURCE_SERIAL_UNSCOPED", "rule_revision": "kickoff-resolve-v1", "entity_ref": v.ID.String(), "field_path": "serial_number", "status": "unknown", "severity": "info", "message": "已保留来源序列号。补齐厂商后可验证正式序列号身份。", "evidence_refs": candidateEvidence(*v), "blocks_scenarios": []string{}, "conflict_refs": []string{}})
			} else {
				v.Risk = "high"
				v.Identity = &cm.CmdbIdentityKey{Provider: "kickoff", EntityFamily: textField(a, "asset_type"), IdentifierType: "serial_number", IdentifierValue: sn, ManufacturerId: match.ManufacturerID}
				v.Diff = append(v.Diff, map[string]any{"field_path": "identity.serial_number.candidate", "old_value": nil, "proposed_value": sn, "fact_state": "planned", "evidence_refs": candidateEvidence(*v)})
			}
		}

		if v.Target == nil {
			for _, field := range []string{"display_name", "asset_type"} {
				v.Diff = append(v.Diff, map[string]any{"field_path": field, "old_value": nil, "proposed_value": a[field], "fact_state": "planned", "evidence_refs": candidateEvidence(*v)})
			}
		}
		if v.Model != nil {
			var oldModel *uuid.UUID
			if v.Target != nil {
				for _, asset := range match.Assets {
					if asset.CiId == *v.Target {
						oldModel = asset.ModelRevisionId
					}
				}
			}
			v.Diff = append(v.Diff, map[string]any{"field_path": "model_revision_id", "old_value": oldModel, "proposed_value": v.Model, "fact_state": "expected", "evidence_refs": candidateEvidence(*v)})
		}

		if v.Target != nil {
			for _, asset := range match.Assets {
				if asset.CiId != *v.Target {
					continue
				}
				if v.Kind == "bind" && modelBindingChange(*v) != nil {
					if asset.ModelRevisionId == nil {
						v.Kind = "enrich"
					} else {
						v.Kind = "update"
						v.Risk = "high"
					}
				}
				if v.Kind == "bind" && v.Identity == nil && modelBindingChange(*v) == nil && match.Assigned[asset.CiId] {
					v.Kind = "no_change"
				}

			}
		}
		v.TemplateModel = v.Model
		if v.TemplateModel == nil && v.Target != nil {
			for _, asset := range match.Assets {
				if asset.CiId == *v.Target {
					v.TemplateModel = asset.ModelRevisionId
					break
				}
			}
		}
		if v.State == "suggested" && pendingNamingInference(*v) {
			v.issue("NAMING_INFERENCE_CONFIRMATION_REQUIRED", "机柜或 U 位来自设备名称推断，请按命名规律批量确认；明确来源字段无需重复确认。", "inference_proposals")
		}
		if v.State == "suggested" {
			v.Issue = "ready_to_" + v.Kind
		}
	}
	return s.enrichModels(ctx, p, vs)
}
func saveResolution(ctx context.Context, tx pgx.Tx, v reviewCandidate) error {
	tag, e := tx.Exec(ctx, `UPDATE kickoff.candidate SET review_state=$2,change_kind=$3,issue_type=$4,risk=$5,target_ci_id=$6,target_revision=$7,model_revision_id=$8,planning_key=$9,diff=$10,rule_results=$11,choices=$12,domain_plan=$14,identity_plan=$15,model_enrichment=$16 WHERE candidate_id=$1 AND revision=$13 AND committed_at IS NULL`, v.ID, v.State, v.Kind, v.Issue, v.Risk, v.Target, v.TargetRevision, v.Model, v.PlanningKey, marsh(v.Diff), marsh(v.Rules), marsh(v.Choices), v.Revision, nullablePlan(v.Plan), nullableIdentity(v.Identity), v.Enrichment)
	if e == nil && tag.RowsAffected() != 1 {
		return iam.Conflict
	}
	return e
}

// 关联按原有200条批次续跑；候选结果和游标同事务保存，失败不跳过未提交批次。
// 进度属于当前worker任务和标准化代次，不复用到另一次入库或重新识别。
type resolutionProgress struct {
	ImportID      uuid.UUID `json:"import_id"`
	Generation    int64     `json:"generation"`
	After         uuid.UUID `json:"after"`
	Relationships bool      `json:"relationships"`
	Complete      bool      `json:"complete"`
}

func (s *Service) resolveImport(ctx context.Context, j jobs.Job, importID uuid.UUID, afterCommit bool) error {
	if s.CMDB == nil {
		return nil
	}
	var p iam.Principal
	var project uuid.UUID
	var dep, origin *uuid.UUID
	var generation int64
	if e := s.IAM.Pool.QueryRow(ctx, `SELECT tenant_id,created_by,project_id,deployment_id,normalization_generation,reprocess_of_import_id FROM kickoff.import_job WHERE import_id=$1`, importID).Scan(&p.TenantID, &p.UserID, &project, &dep, &generation, &origin); e != nil {
		return e
	}
	var saved struct {
		Resolution resolutionProgress `json:"resolution"`
	}
	if len(j.Checkpoint) > 0 {
		if e := json.Unmarshal(j.Checkpoint, &saved); e != nil {
			return e
		}
	}
	progress := saved.Resolution
	if progress.ImportID != importID || progress.Generation != generation {
		progress = resolutionProgress{ImportID: importID, Generation: generation}
	}
	if progress.Complete {
		return nil
	}
	committedOwners, affectedConnections := "", ""
	if afterCommit {
		committedOwners = `WITH committed_owners AS MATERIALIZED (
 SELECT candidate_id::text candidate,result_ci_id::text ci,ARRAY[
   lower(btrim(content#>>'{attributes,display_name}')),lower(btrim(content#>>'{attributes,engineering,device.alias}')),
   lower(btrim(content#>>'{attributes,engineering,location.original_label}'))] names
 FROM kickoff.candidate WHERE import_id=$1 AND committed_at IS NOT NULL AND content->>'entity_type'='device'
) `
		// Source connections already have an explicit plan. Only formal owners
		// that were written by this import can change those source dependencies.
		affectedConnections = ` AND c.content->>'entity_type' IN('device','asset_assembly','rack_placement','port','interface','physical_connection')
 AND (c.content->>'entity_type'<>'physical_connection' OR c.planning_generation_id IS NOT NULL
 OR c.domain_plan IS NULL OR (c.issue_type='CONNECTION_ENDPOINTS_REQUIRED' AND NOT (c.domain_plan ? 'source_endpoints'))
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(c.domain_plan->'source_endpoints') ep
   JOIN committed_owners owner ON ep->>'asset_candidate_id'=owner.candidate OR ep->>'asset_id'=owner.ci
       OR lower(nullif(btrim(ep->>'owner_label'),''))=ANY(owner.names)))`
	}
	rows, e := s.IAM.Pool.Query(ctx, committedOwners+`SELECT `+reviewColumns+` FROM kickoff.candidate c
 WHERE import_id=$1 AND review_state IN('suggested','needs_input') AND issue_type<>'deferred' AND committed_at IS NULL
 AND ((content->>'entity_type'<>'device'),candidate_id)>($3,$2)`+affectedConnections+`
 ORDER BY (content->>'entity_type'<>'device'),candidate_id LIMIT 201`, importID, progress.After, progress.Relationships)
	if e != nil {
		return e
	}
	vs := []reviewCandidate{}
	for rows.Next() {
		v, e := scanReview(rows)
		if e != nil {
			rows.Close()
			return e
		}
		vs = append(vs, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(vs) == 0 {
		return nil
	}
	more := len(vs) > 200
	if more {
		vs = vs[:200]
	}
	// Save device eligibility before validating relations that reference those candidates.
	if textField(vs[0].Content, "entity_type") == "device" {
		boundary := slices.IndexFunc(vs, func(v reviewCandidate) bool { return textField(v.Content, "entity_type") != "device" })
		if boundary > 0 {
			vs, more = vs[:boundary], true
		}
	}
	if origin != nil {
		if e = s.inheritReviewedModelSelections(ctx, *origin, vs); e != nil {
			return e
		}
	}
	if e = s.resolveCandidates(ctx, p, project, dep, vs); e != nil {
		return e
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return e
	}
	for _, v := range vs {
		if e = saveResolution(ctx, tx, v); e != nil {
			return e
		}
		if origin != nil && idField(v.Resolution, "model_revision_id") != nil {
			if _, e = tx.Exec(ctx, `UPDATE kickoff.candidate SET resolution=$2 WHERE candidate_id=$1`, v.ID, marsh(v.Resolution)); e != nil {
				return e
			}
		}
	}
	progress.After = vs[len(vs)-1].ID
	progress.Relationships = textField(vs[0].Content, "entity_type") != "device"
	progress.Complete = !more
	if _, e = tx.Exec(ctx, `UPDATE kickoff.job SET checkpoint=jsonb_set(checkpoint,'{resolution}',$3::jsonb),updated_at=now() WHERE job_id=$1 AND lease_token=$2`, j.ID, j.Token, marsh(progress)); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	if more {
		return jobs.ErrYield
	}
	return nil
}

func nullablePlan(v *ports.ImportRelationPlan) any {
	if v == nil {
		return nil
	}
	return marsh(v)
}

func nullableIdentity(v *cm.CmdbIdentityKey) any {
	if v == nil {
		return nil
	}
	return marsh(v)
}

// 候选保留有效型号；只有真正改变绑定时才请求CMDB写入。
func modelBindingChange(v reviewCandidate) *uuid.UUID {
	if v.Model == nil {
		return nil
	}
	if v.Target != nil {
		for _, field := range v.Diff {
			if field["field_path"] == "model_revision_id" && fmt.Sprint(field["old_value"]) == v.Model.String() {
				return nil
			}
		}
	}
	return v.Model
}

func effectiveModel(v reviewCandidate) *uuid.UUID {
	if v.Model != nil {
		return v.Model
	}
	if v.TemplateModel != nil {
		return v.TemplateModel
	}
	var snapshot struct {
		Model struct {
			ID *uuid.UUID `json:"model_revision_id"`
		} `json:"model_revision"`
	}
	if json.Unmarshal(v.Enrichment, &snapshot) == nil {
		return snapshot.Model.ID
	}
	return nil
}

func hasModelChoice(v reviewCandidate, id uuid.UUID) bool {
	for _, choice := range v.Choices {
		if choice["kind"] == "model_revision" && fmt.Sprint(choice["id"]) == id.String() {
			return true
		}
	}
	return false
}

func plannedPortTopology(fields map[string]any) *cm.CmdbPlannedPortTopology {
	path := textField(fields, "network.template_path")
	if path == "" {
		return nil
	}
	out := &cm.CmdbPlannedPortTopology{TemplatePath: path}
	if mode := textField(fields, "network.planned_port_mode"); mode != "" {
		channel, parent := textField(fields, "network.planning_channel_path"), textField(fields, "network.parent_port_name")
		state := cm.CmdbPlannedPortTopologyChannelState(textField(fields, "network.port_state"))
		out.ChannelPath, out.ParentPortName, out.PortMode = &channel, &parent, &mode
		if state.Valid() {
			out.ChannelState = &state
		}
	}
	if connector := textField(fields, "network.connector"); connector != "" {
		out.Connector = &connector
	}
	return out
}
