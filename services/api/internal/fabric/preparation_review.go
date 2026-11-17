package fabric

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/fabric/skill"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
)

func groupPreparation(preps []f.FabricDevicePreparation) []f.FabricPreparationIssueGroup {
	groups := map[string]*f.FabricPreparationIssueGroup{}
	for _, v := range preps {
		for _, i := range v.Issues {
			key := string(i.Stage) + ":" + string(i.Field)
			g := groups[key]
			if g == nil {
				g = &f.FabricPreparationIssueGroup{GroupRef: key, Field: f.FabricPreparationIssueGroupField(i.Field), Stage: f.FabricPreparationIssueGroupStage(i.Stage), Message: i.Message, Action: i.Action, AssetIds: []uuid.UUID{}}
				groups[key] = g
			}
			g.AssetIds = append(g.AssetIds, v.AssetId)
			g.Count++
		}
	}
	keys := []string{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []f.FabricPreparationIssueGroup{}
	for _, k := range keys {
		out = append(out, *groups[k])
	}
	return out
}
func (s *Service) reviewPreparation(w http.ResponseWriter, r *http.Request, in f.FabricAssistantRequest) error {
	result, e := s.buildPreparationReview(r, in)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, result)
	return nil
}
func (s *Service) buildPreparationReview(r *http.Request, in f.FabricAssistantRequest) (result f.FabricAssistantResponse, err error) {
	if _, e := s.scope(r, "fabric.blueprint.write", false); e != nil {
		return result, e
	}
	actor := *iam.Current(r)
	workspace, e := s.workspace(r.Context(), actor)
	if e != nil {
		return result, e
	}
	if in.ExpectedWorkspaceRevision == nil || *in.ExpectedWorkspaceRevision != workspace.Revision {
		return result, iam.Conflict
	}
	if s.Gateway == nil {
		return result, iam.Unavailable
	}
	assets, e := s.preparationAssets(r.Context(), actor, workspace, in.AssetIds)
	if e != nil {
		return result, e
	}
	if len(assets) == 0 {
		return result, taskError("PREPARATION_NO_NETWORK_DEVICES", "当前固定输入没有网络设备，无法发起实施信息核查")
	}
	preps := []f.FabricDevicePreparation{}
	for start := 0; start < len(assets); start += 200 {
		end := start + 200
		if end > len(assets) {
			end = len(assets)
		}
		page, e := s.devicePreparation(r.Context(), actor, workspace, assets[start:end])
		if e != nil {
			return result, e
		}
		preps = append(preps, page...)
	}
	groups := groupPreparation(preps)
	groupRefs := []string{"project_context"}
	for _, g := range groups {
		groupRefs = append(groupRefs, g.GroupRef)
	}
	// AI sees engineering groups rather than thousands of repeated per-device records. Exact members remain in the response.
	type family struct {
		ModelRevisionID   *uuid.UUID     `json:"model_revision_id"`
		ModelName         *string        `json:"model_name"`
		Role              *string        `json:"role"`
		Count             int            `json:"count"`
		SourceEngineering map[string]int `json:"reviewed_engineering_field_coverage,omitempty"`
	}
	families := map[string]*family{}
	for _, a := range assets {
		key := string(jsonBytes([]any{a.ModelRevisionId, a.DeviceRole}))
		v := families[key]

		if v == nil {
			v = &family{ModelRevisionID: a.ModelRevisionId, ModelName: a.ModelName, Role: a.DeviceRole, SourceEngineering: map[string]int{}}
			families[key] = v
		}
		if a.SourceDetails != nil && a.SourceDetails.Engineering != nil {
			for field, value := range *a.SourceDetails.Engineering {
				if strings.TrimSpace(value) != "" {
					v.SourceEngineering[field]++
				}
			}
		}

		v.Count++
	}
	familyKeys := []string{}
	for k := range families {
		familyKeys = append(familyKeys, k)
	}
	sort.Strings(familyKeys)
	summaries := []family{}
	for _, k := range familyKeys {
		summaries = append(summaries, *families[k])
	}
	models := []map[string]any{}
	modelIDs := map[uuid.UUID]bool{}
	for _, a := range assets {
		if a.ModelRevisionId != nil {
			modelIDs[*a.ModelRevisionId] = true
		}
	}
	if len(modelIDs) > 0 {
		cursor := ""
		for {
			response, e := s.CMDB.ReadFabricInput(r.Context(), actor, workspace.ProjectId, workspace.DeploymentId, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, "model_revisions", cursor, 200)
			if e != nil {
				return result, e
			}
			page, e := response.AsCmdbFabricModelRevisionsPage()
			if e != nil {
				return result, e
			}
			for _, m := range page.Items {
				if modelIDs[m.ModelRevisionId] {
					count := 0
					if m.PortTemplates != nil {
						count = len(*m.PortTemplates)
					}
					models = append(models, map[string]any{"model_revision_id": m.ModelRevisionId, "specification": m.Specification, "expected_port_template_count": count, "source_evidence": m.SourceEvidence})
				}
			}
			if !page.HasMore || page.NextCursor == nil {
				break
			}
			cursor = *page.NextCursor
		}
	}
	compact := []map[string]any{}
	for _, g := range groups {
		compact = append(compact, map[string]any{"group_ref": g.GroupRef, "field": g.Field, "stage": g.Stage, "device_count": g.Count, "finding": g.Message, "action": g.Action})
	}
	var pack *uuid.UUID
	refs := []f.FabricKnowledgeReference{}
	chunks := []string{}
	knowledge := []map[string]any{}
	if s.Knowledge != nil {
		pack, e = s.Knowledge.ActiveRevision(r.Context())
		if e != nil {
			return result, e
		}
		if pack != nil {
			queries := []string{"switch deployment prerequisites management SSH network interface addressing"}
			seen := map[string]bool{}
			for _, v := range summaries {
				if v.ModelName != nil && !seen[*v.ModelName] {
					queries = append(queries, *v.ModelName+" deployment configuration prerequisites")
					seen[*v.ModelName] = true
				}
			}
			for start := 0; start < len(queries); start += 200 {
				end := start + 200
				if end > len(queries) {
					end = len(queries)
				}
				found, e := s.Knowledge.SearchBatch(r.Context(), *pack, queries[start:end])
				if e != nil {
					return result, e
				}
				for _, c := range found {
					key := c.ChunkId.String()
					if seen[key] {
						continue
					}
					seen[key] = true
					chunks = append(chunks, key)
					refs = append(refs, f.FabricKnowledgeReference{ChunkId: c.ChunkId, SourceRevisionId: c.SourceRevisionId, Title: c.Title, Section: c.Section, CanonicalUrl: c.CanonicalURL, ContentHash: c.ContentHash})
					knowledge = append(knowledge, map[string]any{"chunk_id": c.ChunkId, "title": c.Title, "section": c.Section, "text": c.Text})
				}
			}
		}
	}
	language := "zh-CN"
	if strings.HasPrefix(r.Header.Get("Accept-Language"), "en") || in.Prompt != nil && strings.Contains(*in.Prompt, "English") {
		language = "en"
	}
	input := map[string]any{"project_id": workspace.ProjectId, "kickoff_release_id": workspace.KickoffReleaseId, "cmdb_revision_id": workspace.CmdbRevisionId, "workspace_revision": workspace.Revision, "ip_plan_revision_id": workspace.IpPlanRevisionId, "device_count": len(assets), "families": summaries, "model_specs": models, "issue_groups": compact, "approved_knowledge": knowledge, "response_language": language}
	generated, e := s.Gateway.GenerateStructured(r.Context(), aigateway.Request{TenantID: *actor.TenantID, ProjectID: workspace.ProjectId, ActorID: actor.UserID, OperationID: uuid.New(), Task: "fabric.planning", PackRevision: pack, PromptVersion: skill.Version, SkillVersion: skill.Version, SchemaVersion: skill.Version, Prompt: skill.PreparationPrompt, Schema: skill.PreparationSchema(groupRefs, chunks), Context: jsonBytes(input)})
	if e != nil {
		return result, &iam.Failure{Status: 503, Code: "FABRIC_AI_UNAVAILABLE", Message: fmt.Sprintf("工程核查建议暂不可用：%v；设备缺项和 Excel 补充仍可继续", e)}
	}
	var candidate struct {
		Summary string                      `json:"summary"`
		Advice  []f.FabricPreparationAdvice `json:"advice"`
	}
	if e = json.Unmarshal(generated.JSON, &candidate); e != nil {
		return result, e
	}
	if e = validatePreparationAdvice(candidate.Summary, candidate.Advice, groupRefs, chunks); e != nil {
		return result, e
	}
	used := map[string]bool{}
	for _, a := range candidate.Advice {
		for _, id := range a.KnowledgeChunkIds {
			used[id.String()] = true
		}
	}
	cited := []f.FabricKnowledgeReference{}
	for _, v := range refs {
		if used[v.ChunkId.String()] {
			cited = append(cited, v)
		}
	}
	plan, e := s.plan(r.Context(), workspace)
	if e != nil {
		return result, e
	}
	review := f.FabricPreparationReview{Summary: candidate.Summary, DeviceCount: len(assets), Groups: groups, Advice: candidate.Advice, KnowledgeAvailable: len(chunks) > 0}

	return f.FabricAssistantResponse{Summary: candidate.Summary, Recommendations: []f.FabricRecommendation{}, MissingInformation: []string{}, PreparationReview: &review, References: cited, KnowledgePackRevisionId: pack, CmdbRevisionId: workspace.CmdbRevisionId, WorkspaceRevision: workspace.Revision, PlanRevision: plan.Revision, ProviderId: generated.ProviderID, ModelId: generated.ModelID}, nil
}
func validatePreparationAdvice(summary string, advice []f.FabricPreparationAdvice, groups, chunks []string) error {
	allowed := map[string]bool{}
	for _, v := range groups {
		allowed[v] = true
	}
	citations := map[string]bool{}
	for _, v := range chunks {
		citations[v] = true
	}
	seen := map[string]bool{}
	if len([]rune(summary)) > 160 || len(advice) > 8 {
		return aigateway.ErrInvalidOutput
	}
	for _, v := range advice {
		if !allowed[v.GroupRef] || seen[v.GroupRef] || len([]rune(v.Finding)) > 100 || len([]rune(v.Recommendation)) > 240 || len(v.KnowledgeChunkIds) > 3 {
			return aigateway.ErrInvalidOutput
		}
		seen[v.GroupRef] = true
		for _, id := range v.KnowledgeChunkIds {
			if !citations[id.String()] {
				return aigateway.ErrInvalidOutput
			}
		}
	}
	return nil
}
