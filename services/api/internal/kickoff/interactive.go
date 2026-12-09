package kickoff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/database"
)

func planningAIFailure(err error) string {
	for _, cause := range []error{
		aigateway.ErrDisabled, aigateway.ErrUnavailable, aigateway.ErrInvalidOutput,
		aigateway.ErrBudget, aigateway.ErrContext, aigateway.ErrBusy, context.DeadlineExceeded, context.Canceled,
	} {
		if errors.Is(err, cause) {
			return cause.Error()
		}
	}
	if strings.Contains(err.Error(), "KNOWLEDGE_EVIDENCE_REQUIRED") {
		return "KNOWLEDGE_EVIDENCE_REQUIRED"
	}
	return "ENGINEERING_PROPOSAL_UNAVAILABLE"
}

type importOriginKey struct{}
type planningStageGenerationKey struct{}
type planningStagingImportKey struct{}

func interactiveCandidateID(r *http.Request, id uuid.UUID, key string) uuid.UUID {
	version, _ := r.Context().Value(planningStageGenerationKey{}).(string)
	return uuid.NewSHA1(id, []byte("interactive:"+version+key))
}

func setImportOrigin(r *http.Request, origin string) {
	*r = *r.WithContext(context.WithValue(r.Context(), importOriginKey{}, origin))
}

func (s *Service) interactiveScope(r *http.Request, db database.DBTX, permission string) (uuid.UUID, error) {
	p := iam.Current(r)
	if p.ProjectID == nil {
		return uuid.Nil, iam.Invalid
	}
	if err := s.Projects.CheckEngineeringScope(r.Context(), db, p, *p.ProjectID, p.DeploymentID, permission, r.Method != "GET"); err != nil {
		return uuid.Nil, err
	}
	iam.EngineeringAudit(r, p.ProjectID, p.DeploymentID)
	var mode string
	if err := db.QueryRow(r.Context(), `SELECT mode FROM kickoff.project_mode WHERE project_id=$1`, *p.ProjectID).Scan(&mode); err != nil {
		return uuid.Nil, failure("KICKOFF_MODE_REQUIRED")
	}
	if mode != "interactive_engineering" {
		return uuid.Nil, failure("KICKOFF_MODE_CONFLICT")
	}
	return *p.ProjectID, nil
}

// 旧输入版本继续用于审计；工作台读取草稿时移除已废弃的组级功耗，避免随表单回传。
const interactiveDraftInput = `CASE
 WHEN p.input @? '$.device_groups[*].planning_power_override_w' THEN
 jsonb_set(p.input, '{device_groups}', (SELECT jsonb_agg(entry - 'planning_power_override_w' ORDER BY position)
 FROM jsonb_array_elements(p.input->'device_groups') WITH ORDINALITY AS groups(entry, position)))
 ELSE p.input END`

const interactiveJSON = `jsonb_build_object('plan_id',p.plan_id,'import_id',p.plan_id,'source_document_id',p.source_document_id,'scope',jsonb_build_object('project_id',j.project_id,'deployment_id',j.deployment_id),'input',` + interactiveDraftInput + `,'input_hash',p.input_hash,'knowledge_pack_revision',j.versions->'knowledge_pack_revision','proposal_revision',p.proposal_revision,'proposal',p.proposal,'created_at',p.created_at,'input_version',p.input_version,'latest_generation_id',(SELECT generation_id FROM kickoff.planning_run WHERE plan_id=p.plan_id ORDER BY created_at DESC LIMIT 1))`

func (s *Service) patterns(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.read"); err != nil {
		return err
	}
	cat := skill.EngineeringCatalog()
	platformModels := skill.PlatformModels()
	cat.PlatformModelIds = &platformModels
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, raw := range r.URL.Query()["model_revision_id"] {
		id, err := uuid.Parse(raw)
		if err != nil {
			return iam.Invalid
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	if len(ids) == 0 {
		iam.JSON(w, 200, cat)
		return nil
	}
	if len(ids) > 200 {
		return iam.Invalid
	}
	reader, ok := s.CMDB.(importModelTemplates)
	if !ok {
		return iam.Unavailable
	}
	models, err := reader.ImportModelTemplates(r.Context(), *iam.Current(r), ids)
	if err != nil {
		return err
	}
	var out map[string]any
	if err = json.Unmarshal(marsh(cat), &out); err != nil {
		return err
	}
	caps := []cm.CmdbModelRevision{}
	for _, id := range ids {
		if model, ok := models[id]; ok {
			caps = append(caps, model)
		}
	}
	out["model_capabilities"] = caps
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) interactivePlanAccess(r *http.Request, permission string) (uuid.UUID, uuid.UUID, error) {
	project, err := s.interactiveScope(r, s.IAM.Pool, permission)
	if err != nil {
		return uuid.Nil, project, err
	}
	id, err := iam.ID(r, "planId")
	if err != nil {
		return id, project, err
	}
	var exists bool
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.interactive_plan p JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE p.plan_id=$1 AND j.tenant_id=$2 AND j.project_id=$3 AND j.deployment_id IS NOT DISTINCT FROM $4::uuid)`, id, iam.Current(r).TenantID, project, iam.Current(r).DeploymentID).Scan(&exists)
	if err == nil && !exists {
		err = iam.Missing
	}
	setImportOrigin(r, "interactive_engineering")
	return id, project, err
}
func (s *Service) getInteractivePlan(w http.ResponseWriter, r *http.Request) error {
	id, _, err := s.interactivePlanAccess(r, "kickoff.import.read")
	if err != nil {
		return err
	}
	return s.one(w, r, `SELECT `+interactiveJSON+` FROM kickoff.interactive_plan p JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE plan_id=$1`, id)
}

// A snapshot is an actual JSON artifact in object storage, never a fabricated workbook.
func (s *Service) planningSnapshot(r *http.Request, tx pgx.Tx, project, id uuid.UUID, value any) (uuid.UUID, error) {
	body := marsh(value)
	hash := sha256.Sum256(body)
	source := uuid.New()
	key := "kickoff/" + iam.Current(r).TenantID.String() + "/" + project.String() + "/planning/" + source.String() + ".json"
	if s.Store == nil {
		return source, iam.Unavailable
	}
	store, err := s.Store(r.Context())
	if err != nil {
		return source, err
	}
	if err = store.Put(r.Context(), key, bytes.NewReader(body), int64(len(body)), "application/json", base64.StdEncoding.EncodeToString(hash[:])); err != nil {
		return source, err
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,deployment_id,created_by,filename,mime_type,size_bytes,checksum,object_key,scan_state,parse_state,source_kind) VALUES($1,$2,$3,$4,$5,$6,'application/json',$7,$8,$9,'not_applicable','completed','planning_snapshot')`, source, iam.Current(r).TenantID, project, iam.Current(r).DeploymentID, iam.Current(r).UserID, "planning-"+id.String()+".json", len(body), hex.EncodeToString(hash[:]), key)
	if err != nil {
		_ = store.Delete(r.Context(), key)
	}
	return source, err
}
func (s *Service) createInteractivePlan(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if err != nil {
		return err
	}
	var in c.KickoffInteractiveInput
	if err := decodeInteractiveDraft(r, &in); err != nil {
		return err
	}
	normalizeComputeGroups(&in)
	if err := validatePlanningInput(in); err != nil {
		return err
	}
	if strings.TrimSpace(in.DisplayName) == "" || len(in.DeviceGroups) == 0 || len(in.DeviceGroups) > 200 || len(in.EquipmentProfiles) > 7 || !in.NetworkTechnology.Valid() {
		return iam.Invalid
	}
	seen := map[string]bool{}
	for _, g := range in.DeviceGroups {
		if g.GroupKey == "" || seen[g.GroupKey] || g.Quantity < 1 || g.Quantity > 100000 || g.AssetType == "" {
			return iam.Invalid
		}
		seen[g.GroupKey] = true
	}
	for _, family := range in.EquipmentProfiles {
		if !family.Valid() {
			return iam.Invalid
		}
	}
	_, raw, err := s.writeResponse(r, "interactive_create", map[string]any{"project": project, "deployment": iam.Current(r).DeploymentID, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		id := uuid.New()
		if _, err := s.interactiveScope(r, tx, "kickoff.import.create"); err != nil {
			return id, nil, err
		}
		source, err := s.planningSnapshot(r, tx, project, id, in)
		if err != nil {
			return id, nil, err
		}
		var pack *uuid.UUID
		if err = tx.QueryRow(r.Context(), `SELECT (SELECT revision_id FROM platform.knowledge_active WHERE singleton)`).Scan(&pack); err != nil {
			return id, nil, err
		}
		versions := map[string]any{"schema_version": "1.0.0", "normalization_revision": "interactive-input-v1", "rule_revision": "kickoff-resolve-v1", "mapping_revision_ids": []uuid.UUID{}, "knowledge_pack_revision": pack, "source_revision_ids": []uuid.UUID{source}}
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,deployment_id,created_by,display_name,mode,state,versions,equipment_profiles,origin_mode) VALUES($1,$2,$3,$4,$5,$6,'initial','awaiting_review',$7,$8,'interactive_engineering')`, id, iam.Current(r).TenantID, project, iam.Current(r).DeploymentID, iam.Current(r).UserID, in.DisplayName, marsh(versions), in.EquipmentProfiles)
		if err != nil {
			return id, nil, err
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.import_file(import_id,source_document_id,tenant_id,project_id,state) VALUES($1,$2,$3,$4,'succeeded')`, id, source, iam.Current(r).TenantID, project)
		if err != nil {
			return id, nil, err
		}
		hash := sha256.Sum256(marsh(in))
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.interactive_plan(plan_id,source_document_id,input,input_hash) VALUES($1,$2,$3,$4)`, id, source, marsh(in), hex.EncodeToString(hash[:]))
		if err != nil {
			return id, nil, err
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.planning_input_version(plan_id,version,source_document_id,input,input_hash) VALUES($1,1,$2,$3,$4)`, id, source, marsh(in), hex.EncodeToString(hash[:]))
		if err != nil {
			return id, nil, err
		}
		evidence := uuid.NewSHA1(source, []byte("input"))
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalized_value,normalization_rule_revision) VALUES($1,$2,$3,$4,$5,$5,'interactive-input-v1')`, evidence, id, source, marsh(map[string]any{"kind": "json_pointer", "pointer": "", "input_hash": hex.EncodeToString(hash[:])}), marsh(in))
		if err != nil {
			return id, nil, err
		}
		var out json.RawMessage
		err = tx.QueryRow(r.Context(), `SELECT `+interactiveJSON+` FROM kickoff.interactive_plan p JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE p.plan_id=$1`, id).Scan(&out)
		return id, out, err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, raw)
	return nil
}
func (s *Service) proposeInteractive(w http.ResponseWriter, r *http.Request) error {
	id, project, err := s.interactivePlanAccess(r, "kickoff.import.create")
	if err != nil {
		return err
	}
	var in c.KickoffInteractiveProposalRequest
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	// Read an authorized exact replay before invoking AI or checking a newer proposal revision.
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 200 {
		return iam.Invalid
	}
	commandInput := map[string]any{"project": project, "plan": id, "input": in}
	var oldHash string
	var previous json.RawMessage
	replayErr := s.IAM.Pool.QueryRow(r.Context(), `SELECT request_hash,response FROM kickoff.command_receipt WHERE tenant_id=$1 AND actor_id=$2 AND operation='interactive_proposal' AND idempotency_key=$3`, iam.Current(r).TenantID, iam.Current(r).UserID, key).Scan(&oldHash, &previous)
	if replayErr == nil {
		sum := sha256.Sum256(marsh(commandInput))
		if oldHash != hex.EncodeToString(sum[:]) {
			return failure("IDEMPOTENCY_CONFLICT")
		}
		iam.JSON(w, 200, previous)
		return nil
	}
	if replayErr != pgx.ErrNoRows {
		return replayErr
	}
	// AI is outside the database transaction; saving compares the pinned input/proposal version.
	var input c.KickoffInteractiveInput
	var source uuid.UUID
	var pack *uuid.UUID
	var current int
	var inputRaw json.RawMessage
	var inputHash string
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT p.input,p.input_hash,p.source_document_id,(j.versions->>'knowledge_pack_revision')::uuid,p.proposal_revision FROM kickoff.interactive_plan p JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE p.plan_id=$1`, id).Scan(&inputRaw, &inputHash, &source, &pack, &current)
	if err != nil {
		return err
	}
	if current != in.ExpectedRevision {
		return iam.Conflict
	}
	if err = json.Unmarshal(inputRaw, &input); err != nil {
		return err
	}
	if matched, ok := r.Context().Value(planningModelsKey{}).(c.KickoffInteractiveInput); ok {
		input = matched
	}
	input = planning.WithoutDraftAccessGrouping(input)
	families := []string{}
	for _, f := range input.EquipmentProfiles {
		families = append(families, string(f))
	}
	metadata := map[string]any{"input_hash": inputHash, "knowledge_pack_revision": pack, "catalog_version": skill.EngineeringCatalog().Version, "skill_version": skill.Version, "prompt_version": skill.PlanningPromptVersion, "mode": in.Mode}
	proposal := c.KickoffEngineeringProposal{Assumptions: []string{}, Warnings: []string{}, KnowledgeEvidenceRefs: []uuid.UUID{}, NetworkPlanes: []string{}}
	confirmed, alreadySelected := r.Context().Value(planningConfirmedProposalKey{}).(c.KickoffEngineeringProposal)
	if alreadySelected {
		proposal = confirmed
		metadata["mode"] = "confirmed_network_design"
	} else if len(families) == 0 && (in.Mode == "manual" || in.Mode == "ai") {
		networks := selectedComputeNetworks(input)
		proposal.Rationale = "按已选设备型号、端口和网络用途生成规划。"
		if len(networks) > 0 {
			proposal.Rationale = "按已选计算网参考及设备端口生成规划，带内、存储与带外按项目设备分配。"
		}
		if s.SkillEnabled && s.Skill != nil {
			knowledgeContext := skill.PlanningContext(input, nil, networks...)
			knowledgeContext["network_architecture_skill"] = true
			evidence, _, _, receipt := s.Skill.DemandReferenceEvidence(r.Context(), skill.Input{
				PackRevision: pack, Context: knowledgeContext,
			}, networks)
			for _, item := range evidence {
				if item.Approved && !slices.Contains(proposal.KnowledgeEvidenceRefs, item.ID) {
					proposal.KnowledgeEvidenceRefs = append(proposal.KnowledgeEvidenceRefs, item.ID)
				}
			}
			if saved := receipt.PlanningReceipt(proposal.KnowledgeEvidenceRefs); saved != nil {
				metadata["retrieval"] = saved
			}
		}
	} else if in.Mode == "manual" {
		if in.ReferenceId == nil || in.PatternIds == nil {
			return iam.Invalid
		}
		proposal.ReferenceId = *in.ReferenceId
		proposal.ReferenceIds = in.ReferenceIds
		proposal.PatternIds = *in.PatternIds
		proposal.Rationale = "工程师选择已有参考与规则；具体能力由型号修订和确定性计算提供。"
	} else if in.Mode == "ai" {
		modelIDs := []uuid.UUID{}
		for _, group := range input.DeviceGroups {
			if group.ModelRevisionId != nil {
				modelIDs = append(modelIDs, *group.ModelRevisionId)
			}
		}
		modelContext := map[string]any{}
		templates := make(map[uuid.UUID]cm.CmdbModelRevision, len(modelIDs))
		if candidates, ok := r.Context().Value(planningCatalogKey{}).([]cm.CmdbModelRevision); ok {
			for _, m := range candidates {
				if m.Specification.Infrastructure != nil && m.Specification.Infrastructure.Category == "switch" {
					modelContext[m.ModelRevisionId.String()] = m
				}
			}
		}
		if cached, ok := r.Context().Value(planningTemplatesKey{}).(map[uuid.UUID]cm.CmdbModelRevision); ok {
			for _, id := range modelIDs {
				if model, ok := cached[id]; ok {
					modelContext[id.String()] = model
					templates[id] = model
				}
			}
		} else if len(modelIDs) > 0 {
			reader, ok := s.CMDB.(importModelTemplates)
			if !ok {
				return iam.Unavailable
			}
			models, e := reader.ImportModelTemplates(r.Context(), *iam.Current(r), modelIDs)
			if e != nil {
				return e
			}
			if e = s.loadDocumentPrograms(r.Context(), pack, models); e != nil {
				return e
			}
			for id, model := range models {
				modelContext[id.String()] = model
				templates[id] = model
			}
			if e = applyPlanningModelProfiles(&input, templates); e != nil {
				return e
			}
		}
		recommended, networks, resolved := planning.ResolveReviewedCompute(input, templates)
		aiContext := skill.PlanningContext(input, modelContext, networks...)
		aiContext["review_reference_ids"], aiContext["basepod_wiring_refs"] = planning.ReferenceSearchScope(input, recommended, templates)
		aiContext["reviewed_compute_networks"] = networks
		aiContext["compute_review_complete"] = resolved
		if planning.HasComputeOverrides(input.SiteConstraints) {
			summary := aiContext["input"].(map[string]any)
			summary["project_default_network_technology"] = summary["network_technology"]
			summary["project_default_compute_pattern"] = summary["compute_pattern"]
			summary["network_technology"], summary["compute_pattern"] = "recommend", nil
		}
		var result skill.Result
		var p *c.KickoffEngineeringProposal
		e := skill.ErrDisabled
		if s.Skill != nil {
			result, p, e = s.Skill.Propose(r.Context(), skill.Input{TenantID: *iam.Current(r).TenantID, ActorID: iam.Current(r).UserID, ProjectID: project, ImportID: id, SourceID: source, PackRevision: pack, Authorized: true, AIAllowed: s.SkillEnabled, Context: aiContext, Evidence: []skill.Evidence{{ID: uuid.NewSHA1(source, []byte("input")), ImportID: id, ProjectID: project, SourceID: source, Kind: "project_input", Text: "Pinned project input snapshot " + inputHash + "; project engineering summary is supplied in context.", Locator: map[string]any{"kind": "json_pointer", "pointer": ""}}}}, families)
		}
		metadata["provider_id"] = result.ProviderID
		metadata["model_id"] = result.ModelID
		metadata["attempts"] = result.Attempts
		if e != nil && !resolved {
			var conflict *skill.PlanningReferenceIntentConflict
			if errors.As(e, &conflict) {
				return planningError("ENGINEERING_REFERENCE_INTENT_CONFLICT", conflict.Error())
			}
			return &iam.Failure{Status: 503, Code: "ENGINEERING_PROPOSAL_UNAVAILABLE", Message: e.Error()}
		}
		if p != nil {
			proposal = *p
		} else {
			metadata["mode"] = "catalog"
			metadata["ai_unavailable"] = e != nil
			if e != nil {
				metadata["ai_failure"] = planningAIFailure(e)
			}
			proposal.Rationale = "按设备型号与工程输入匹配参考架构，并按项目端口及容量核算。"
		}
		if resolved {
			// The review and generation use the same compute references. AI
			// remains responsible for advice and applicable candidate details.
			proposal.ReferenceId, proposal.ReferenceIds = recommended.ReferenceId, recommended.ReferenceIds
			proposal.PatternIds = recommended.PatternIds
		}
		if receipt := result.Knowledge.PlanningReceipt(proposal.KnowledgeEvidenceRefs); receipt != nil {
			metadata["retrieval"] = receipt
		}
	} else {
		return iam.Invalid
	}
	// A preferred network technology is input intent, not a hint the model may discard.
	proposal = planning.ApplyNetworkIntent(input, proposal)
	if err = skill.ValidateProposal(proposal, families); err != nil && len(families) > 0 && !alreadySelected {
		return &iam.Failure{Status: 422, Code: "ENGINEERING_REFERENCE_NOT_APPLICABLE", Message: err.Error()}
	}
	if input.NetworkTechnology != "recommend" && !planning.HasComputeOverrides(input.SiteConstraints) {
		for _, rule := range skill.EngineeringCatalog().Patterns {
			if rule.NetworkPlane != "compute" {
				continue
			}
			for _, id := range proposal.PatternIds {
				if id != rule.PatternId {
					continue
				}
				compatible := false
				for _, technology := range rule.Technologies {
					if technology == string(input.NetworkTechnology) || (input.NetworkTechnology == "ethernet" && technology == "roce") {
						compatible = true
					}
				}
				if !compatible {
					return &iam.Failure{Status: 422, Code: "ENGINEERING_TECHNOLOGY_NOT_APPLICABLE", Message: "The selected compute pattern does not support the requested network technology"}
				}
			}
		}
	}
	_, raw, err := s.writeResponse(r, "interactive_proposal", map[string]any{"project": project, "plan": id, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if _, err := s.interactiveScope(r, tx, "kickoff.import.create"); err != nil {
			return id, nil, err
		}
		tag, e := tx.Exec(r.Context(), `UPDATE kickoff.interactive_plan SET proposal=$2,proposal_revision=proposal_revision+1 WHERE plan_id=$1 AND proposal_revision=$3 AND NOT EXISTS(SELECT 1 FROM kickoff.candidate WHERE import_id=$1 AND review_state='accepted')`, id, marsh(proposal), in.ExpectedRevision)
		if e != nil {
			return id, nil, e
		}
		if tag.RowsAffected() != 1 {
			return id, nil, iam.Conflict
		}
		if _, e = tx.Exec(r.Context(), `INSERT INTO kickoff.interactive_proposal_version(plan_id,revision,proposal,metadata) VALUES($1,$2,$3,$4)`, id, in.ExpectedRevision+1, marsh(proposal), marsh(metadata)); e != nil {
			return id, nil, e
		}
		var out json.RawMessage
		e = tx.QueryRow(r.Context(), `SELECT `+interactiveJSON+` FROM kickoff.interactive_plan p JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE plan_id=$1`, id).Scan(&out)
		return id, out, e
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, raw)
	return nil
}

func (s *Service) stageInteractive(w http.ResponseWriter, r *http.Request) error {
	id, project, err := s.interactivePlanAccess(r, "kickoff.review.approve")
	if err != nil {
		return err
	}
	planID := id
	if destination, ok := r.Context().Value(planningStagingImportKey{}).(uuid.UUID); ok {
		id = destination
	}
	setImportOrigin(r, "interactive_engineering")
	var in c.KickoffInteractiveStage
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if len(in.Items) < 1 || len(in.Items) > 200 {
		return iam.Invalid
	}
	seen := map[string]bool{}
	for _, item := range in.Items {
		if item.ItemKey == "" || seen[item.ItemKey] {
			return iam.Invalid
		}
		seen[item.ItemKey] = true
		switch item.EntityType {
		case "device", "port", "interface", "rack_placement", "physical_connection", "asset_assembly":
		default:
			return iam.Invalid
		}
	}
	_, raw, err := s.writeResponse(r, "interactive_stage", map[string]any{"project": project, "plan": id, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if _, _, err := s.lockReview(r, tx, id); err != nil {
			return id, nil, err
		}
		if err := s.reviewIdle(r, tx, id); err != nil {
			return id, nil, err
		}
		var rev int
		if err := tx.QueryRow(r.Context(), `SELECT proposal_revision FROM kickoff.interactive_plan WHERE plan_id=$1 FOR UPDATE`, planID).Scan(&rev); err != nil {
			return id, nil, err
		}
		if rev != in.ExpectedProposalRevision {
			return id, nil, iam.Conflict
		}
		ids := []uuid.UUID{}
		for _, item := range in.Items {
			ids = append(ids, interactiveCandidateID(r, id, item.ItemKey))
		}
		var duplicates int
		if e := tx.QueryRow(r.Context(), `SELECT count(*) FROM kickoff.candidate WHERE candidate_id=ANY($1::uuid[])`, ids).Scan(&duplicates); e != nil {
			return id, nil, e
		}
		if duplicates > 0 {
			return id, nil, failure("PLANNING_ITEMS_ALREADY_STAGED")
		}
		// The submitted deterministic output itself is preserved, so every staged value has a real locator.
		source, e := s.planningSnapshot(r, tx, project, id, in)
		if e != nil {
			return id, nil, e
		}
		chunk := uuid.New()
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count,finished_at) VALUES($1,$2,$3,'normalize','succeeded','interactive-output-v1',0,$4,now())`, chunk, id, source, len(in.Items))
		if e != nil {
			return id, nil, e
		}
		out := c.KickoffInteractiveStageResult{ImportId: id, ChunkId: chunk, CandidateIds: []uuid.UUID{}}
		candidateRows, evidenceRows := [][]any{}, [][]any{}
		var generationID *uuid.UUID
		if raw, ok := r.Context().Value(planningStageGenerationKey{}).(string); ok {
			parsed, e := uuid.Parse(raw)
			if e != nil {
				return id, nil, e
			}
			generationID = &parsed
		}
		for n, item := range in.Items {
			candidate := interactiveCandidateID(r, id, item.ItemKey)
			ev := uuid.NewSHA1(source, []byte(item.ItemKey))
			var attrs map[string]any
			_ = json.Unmarshal(marsh(item.Attributes), &attrs)
			// Keep explicit paired endpoints, using the same canonical syntax as file ingestion.
			if item.EntityType == "physical_connection" {
				for _, side := range []string{"endpoint_a", "endpoint_b"} {
					device, port := textField(attrs, side+"_device"), textField(attrs, side+"_port")
					if device != "" && port != "" {
						paired := device + "/" + port
						if textField(attrs, side) != "" && textField(attrs, side) != paired {
							return id, nil, iam.Invalid
						}
						attrs[side] = paired
					}
				}
			}
			fields := []map[string]any{}
			for field, value := range attrs {
				fields = append(fields, map[string]any{"field_path": field, "source_kind": "human_decision", "project_evidence_ref": ev, "knowledge_evidence_ref": nil, "resolved_locator": map[string]any{"kind": "json_pointer", "pointer": fmt.Sprintf("/items/%d/attributes/%s", n, field)}, "raw_value": value, "normalized_value": value, "resolution_rule_ref": "interactive-output-v1"})
			}
			content := map[string]any{"candidate_id": candidate, "entity_type": item.EntityType, "attributes": attrs, "identity_candidates": []any{}, "relationships": []any{}, "field_evidence": fields, "knowledge_evidence_refs": []any{}, "unresolved_fields": []string{}, "warnings": []string{}}
			if generationID != nil && item.EntityType == "device" {
				if key := generatedPlanningDeviceKey(item.ItemKey); key != "" {
					content["planning_device_key"] = key
				}
			}
			evidenceRows = append(evidenceRows, []any{ev, id, source, marsh(map[string]any{"kind": "json_pointer", "pointer": fmt.Sprintf("/items/%d", n)}), marsh(item), marsh(item), "interactive-output-v1"})
			resolution := map[string]any{}
			if item.ModelRevisionId != nil {
				resolution["model_revision_id"] = item.ModelRevisionId
			}
			candidateRows = append(candidateRows, []any{candidate, id, source, chunk, "suggested", marsh(content), "interactive_planning", marsh(resolution), generationID})
			out.CandidateIds = append(out.CandidateIds, candidate)
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"kickoff", "evidence"}, []string{"evidence_id", "import_id", "source_document_id", "locator", "raw_value", "normalized_value", "normalization_rule_revision"}, pgx.CopyFromRows(evidenceRows)); e != nil {
			return id, nil, e
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"kickoff", "candidate"}, []string{"candidate_id", "import_id", "source_document_id", "chunk_id", "review_state", "content", "issue_type", "resolution", "planning_generation_id"}, pgx.CopyFromRows(candidateRows)); e != nil {
			return id, nil, e
		}
		rows, e := tx.Query(r.Context(), `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE chunk_id=$1 ORDER BY candidate_id`, chunk)
		if e != nil {
			return id, nil, e
		}
		values := []reviewCandidate{}
		for rows.Next() {
			v, er := scanReview(rows)
			if er != nil {
				rows.Close()
				return id, nil, er
			}
			values = append(values, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return id, nil, e
		}
		if e = s.resolveCandidates(r.Context(), *iam.Current(r), project, iam.Current(r).DeploymentID, values); e != nil {
			return id, nil, e
		}
		for _, v := range values {
			if e = saveResolution(r.Context(), tx, v); e != nil {
				return id, nil, e
			}
		}
		_, e = tx.Exec(r.Context(), `UPDATE kickoff.import_job SET revision=revision+1,review_revision=review_revision+1,updated_at=now() WHERE import_id=$1`, id)
		return chunk, marsh(out), e
	})
	if err != nil {
		return err
	}
	// Existing reconciliation computes identity/model/relationship previews in bounded batches.
	iam.JSON(w, 201, raw)
	return nil
}
