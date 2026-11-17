package fabric

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/fabric/skill"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
)

func (s *Service) networkPlanAdvice(r *http.Request, actor iam.Principal, w f.FabricWorkspace, assets []cm.CmdbAsset, decisions *[]f.FabricPlanDecision, implementation *f.FabricImplementationPlan, language string) {
	unavailable := func(message string) { implementation.AiStatus = "unavailable"; implementation.AiMessage = &message }
	if s.Gateway == nil {
		unavailable("AI 暂不可用，可继续选择现有配置方案并保存规划")
		return
	}
	var pack *uuid.UUID
	references := []f.FabricKnowledgeReference{}
	chunks := []string{}
	knowledge := []map[string]any{}
	if s.Knowledge != nil {
		var e error
		pack, e = s.Knowledge.ActiveRevision(r.Context())
		if e != nil {
			unavailable("已审核知识暂不可读取，可继续确定性规划")
			return
		}
		if pack != nil {
			queries := []string{"network implementation Cumulus configuration deployment prerequisites RoCE"}
			seen := map[string]bool{}
			for _, a := range assets {
				if nonempty(a.ModelName) && !seen[*a.ModelName] {
					queries = append(queries, *a.ModelName+" network deployment architecture configuration")
					seen[*a.ModelName] = true
				}
			}
			for start := 0; start < len(queries); start += 200 {
				end := min(start+200, len(queries))
				found, e := s.Knowledge.SearchBatch(r.Context(), *pack, queries[start:end])
				if e != nil {
					unavailable("知识检索暂不可用，可继续确定性规划")
					return
				}
				for _, c := range found {
					key := c.ChunkId.String()
					if seen[key] {
						continue
					}
					seen[key] = true
					chunks = append(chunks, key)
					references = append(references, f.FabricKnowledgeReference{ChunkId: c.ChunkId, SourceRevisionId: c.SourceRevisionId, Title: c.Title, Section: c.Section, CanonicalUrl: c.CanonicalURL, ContentHash: c.ContentHash})
					knowledge = append(knowledge, map[string]any{"chunk_id": c.ChunkId, "title": c.Title, "section": c.Section, "text": c.Text})
				}
			}
		}
	}
	coverage := map[uuid.UUID]f.FabricDevicePreparation{}
	for start := 0; start < len(assets); start += 200 {
		page, e := s.devicePreparation(r.Context(), actor, w, assets[start:min(start+200, len(assets))])
		if e != nil {
			unavailable("工程覆盖信息暂不可读取，保留确定性候选")
			return
		}
		for _, v := range page {
			coverage[v.AssetId] = v
		}
	}
	keys := []string{}
	profileSet := map[string]bool{}
	contextGroups := []map[string]any{}
	for _, d := range *decisions {
		keys = append(keys, d.DecisionKey)
		for _, p := range d.Options {
			profileSet[p.ProfileId.String()] = true
		}
		ports, connections := 0, 0
		planes := map[string]int{}
		for _, id := range d.AssetIds {
			v := coverage[id]
			ports += v.PortCount
			connections += v.ConnectionCount
			if nonempty(v.InheritedPlane) {
				planes[*v.InheritedPlane]++
			}
		}
		contextGroups = append(contextGroups, map[string]any{"decision_key": d.DecisionKey, "domain": d.Domain, "model_name": d.ModelName, "roles": d.Role, "device_count": len(d.AssetIds), "registered_port_count": ports, "connection_endpoint_incidence_count": connections, "explicit_input_planes": planes, "published_compatible_profiles": d.Options, "requirements": d.Requirements, "selection_source": d.SelectionSource, "chosen_profile_id": d.SelectedProfileId, "chosen_profile_revision": d.SelectedProfileRevision})
	}
	profiles := []string{}
	for id := range profileSet {
		profiles = append(profiles, id)
	}
	sort.Strings(profiles)
	context := map[string]any{"project_id": w.ProjectId, "workspace_revision": w.Revision, "cmdb_revision_id": w.CmdbRevisionId, "kickoff_release_id": w.KickoffReleaseId, "ip_plan_revision_id": w.IpPlanRevisionId, "device_count": len(assets), "groups": contextGroups, "approved_knowledge": knowledge, "response_language": language}
	result, e := s.Gateway.GenerateStructured(r.Context(), aigateway.Request{TenantID: *actor.TenantID, ProjectID: w.ProjectId, ActorID: actor.UserID, OperationID: uuid.New(), Task: "fabric.planning", PackRevision: pack, PromptVersion: skill.NetworkPlanVersion, SkillVersion: skill.NetworkPlanVersion, SchemaVersion: skill.NetworkPlanVersion, Prompt: skill.NetworkPlanPrompt, Schema: skill.NetworkPlanSchema(keys, profiles, chunks), Context: jsonBytes(context)})
	if e != nil {
		unavailable("AI 建议未完成：" + e.Error() + "；已有规划候选仍可选择和保存")
		return
	}
	var candidate struct {
		Summary   string `json:"summary"`
		Decisions []struct {
			DecisionKey       string      `json:"decision_key"`
			ProfileId         *uuid.UUID  `json:"profile_id"`
			ProfileRevision   *int        `json:"profile_revision"`
			Recommendation    string      `json:"recommendation"`
			KnowledgeChunkIds []uuid.UUID `json:"knowledge_chunk_ids"`
		} `json:"decisions"`
	}
	if e = json.Unmarshal(result.JSON, &candidate); e != nil || len([]rune(candidate.Summary)) > 300 {
		unavailable("AI 建议格式无效，保留确定性候选")
		return
	}
	byKey := map[string]int{}
	for i, d := range *decisions {
		byKey[d.DecisionKey] = i
	}
	allowedCitations := map[uuid.UUID]bool{}
	for _, c := range chunks {
		if id, e := uuid.Parse(c); e == nil {
			allowedCitations[id] = true
		}
	}
	seen := map[string]bool{}
	advice := []f.FabricPlanAdvice{}
	proposed := append([]f.FabricPlanDecision{}, (*decisions)...)
	used := map[uuid.UUID]bool{}
	for _, v := range candidate.Decisions {
		index, ok := byKey[v.DecisionKey]
		if !ok || seen[v.DecisionKey] || len([]rune(v.Recommendation)) > 300 || len(v.KnowledgeChunkIds) > 3 {
			unavailable("AI 引用了范围外的规划选项，保留确定性候选")
			return
		}
		seen[v.DecisionKey] = true
		for _, id := range v.KnowledgeChunkIds {
			if !allowedCitations[id] {
				unavailable("AI 引用了未提供的知识，保留确定性候选")
				return
			}
			used[id] = true
		}
		d := &proposed[index]
		if v.ProfileId != nil {
			matched := false
			for _, p := range d.Options {
				if p.ProfileId == *v.ProfileId && v.ProfileRevision != nil && p.Revision == *v.ProfileRevision {
					matched = true
					if d.SelectionSource != "user" && d.SelectionSource != "unique" {
						id, revision := p.ProfileId, p.Revision
						d.SelectedProfileId = &id
						d.SelectedProfileRevision = &revision
						d.SelectionSource = "ai"
					}
					break
				}
			}
			if !matched {
				unavailable("AI 选择的方案不适用于当前设备组，保留确定性候选")
				return
			}
		}
		if strings.TrimSpace(v.Recommendation) != "" {
			advice = append(advice, f.FabricPlanAdvice{DecisionKey: v.DecisionKey, Recommendation: v.Recommendation, KnowledgeChunkIds: v.KnowledgeChunkIds})
		}
	}
	*decisions = proposed
	implementation.Advice = advice
	implementation.AiStatus = "applied"
	for _, ref := range references {
		if used[ref.ChunkId] {
			implementation.References = append(implementation.References, ref)
		}
	}
}
