package fabric

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/fabric/skill"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/knowledge"
	kickoffskill "keel/services/api/internal/kickoff/skill"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/aigateway"
)

type networkPlanAdviceScope struct {
	groupKeys      []string
	purposes       []string
	findingCodes   []string
	architecture   []string
	architectureBy string
	cumulus        bool
}

func planningReviewScope(d f.FabricPlanDecision, review *f.FabricImplementationReview) networkPlanAdviceScope {
	scope := networkPlanAdviceScope{}
	if review == nil {
		return scope
	}
	members := map[uuid.UUID]bool{}
	for _, id := range d.AssetIds {
		members[id] = true
	}
	intersects := func(ids []uuid.UUID) bool {
		return slices.ContainsFunc(ids, func(id uuid.UUID) bool { return members[id] })
	}
	if review.NetworkGroups != nil {
		for _, group := range *review.NetworkGroups {
			if intersects(group.AssetIds) {
				scope.groupKeys = append(scope.groupKeys, group.GroupKey)
				if purpose := string(group.Purpose); !slices.Contains(scope.purposes, purpose) {
					scope.purposes = append(scope.purposes, purpose)
				}
			}
		}
	}
	for _, finding := range review.Checks {
		if finding.Domain != nil && string(*finding.Domain) != string(d.Domain) {
			continue
		}
		if finding.GroupKey != nil && !slices.Contains(scope.groupKeys, *finding.GroupKey) {
			continue
		}
		if code := string(finding.Code); intersects(finding.AssetIds) && !slices.Contains(scope.findingCodes, code) {
			scope.findingCodes = append(scope.findingCodes, code)
		}
	}
	return scope
}

var planningFamilyReferences = map[string]string{
	"dgx h100": "dgx-h100-superpod-ib", "dgx h200": "dgx-h200-superpod-ib",
	"dgx b200": "dgx-b200-superpod-ib", "dgx b300": "dgx-b300-spectrum",
	"hgx h100": "hgx-h100-h200-b200", "hgx h200": "hgx-h100-h200-b200",
	"hgx b200": "hgx-h100-h200-b200", "hgx b300": "hgx-b300",
	"gb200 nvl72": "gb200-nvl72", "gb300 nvl72": "gb300-nvl72",
}

func planningArchitectureReferences(models []string) []string {
	refs := []string{}
	for _, family := range planningArchitectureTerms(models) {
		if ref := planningFamilyReferences[family]; ref != "" && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	return refs
}

func planningDecisionArchitecture(scope *networkPlanAdviceScope, assets []uuid.UUID, topology planningTopology, releaseReferences []string) {
	peers := []string{}
	for _, id := range assets {
		peers = append(peers, topology.DevicePeerModels[id]...)
	}
	// 本地端接确定直接对端型号。没有直连主机时，单一架构族可作为整个发布的设计参照。
	peerReferences := planningArchitectureReferences(peers)
	for _, ref := range peerReferences {
		if slices.Contains(releaseReferences, ref) {
			scope.architecture = append(scope.architecture, ref)
		}
	}
	if len(scope.architecture) > 0 {
		scope.architectureBy = "direct_peer"
	} else if len(peerReferences) == 0 && len(releaseReferences) == 1 {
		scope.architecture = releaseReferences
		scope.architectureBy = "release"
	}
}

func planningCumulusProfile(p f.FabricConfigProfile) bool {
	return p.Adapter == "cumulus-nvue-5.16.v1" && (p.NosVersionPrefix == "5.16" || strings.HasPrefix(p.NosVersionPrefix, "5.16."))
}

type networkPlanKnowledgeTopic struct {
	name, purpose, heading, query string
}

var planningArchitectureTopics = []networkPlanKnowledgeTopic{
	{"gpu_compute", "gpu_compute", "compute fabric", `"compute fabric" OR "compute network" OR "west east fabric" OR "rail aligned"`},
	{"storage_ethernet", "storage", "ethernet storage fabric", `"ethernet storage fabric" OR "storage network" RoCE OR storage RoCE`},
	{"storage_infiniband", "storage", "infiniband storage fabric", `"infiniband storage fabric" OR "storage network" InfiniBand OR storage InfiniBand`},
	{"inband", "inband", "in-band management", `"in-band management" OR "inband network" OR "host management" OR "CPU fabric"`},
	{"oob", "oob", "out-of-band management", `"out-of-band management" OR "oob management" OR "BMC network" OR IPMI`},
}

// 只从对应源和配置域检索官方 Cumulus 5.16 内容，避免混用其他 NOS 或软件版本。
var planningCumulusTopics = map[string]networkPlanKnowledgeTopic{
	"Quick-Start-Guide/": {name: "baseline", query: `hostname OR "management VRF" OR DNS OR NTP`},
	"Layer-1-and-Switch-Ports/Interface-Configuration-and-Management/Switch-Port-Attributes/": {
		name: "port", query: `"link speed" "auto-negotiation" OR "enable or disable FEC" OR "configure the MTU" OR "link breakout"`,
	},
	"Layer-3/Border-Gateway-Protocol-BGP/Basic-BGP-Configuration/": {
		name: "routing", query: `"BGP unnumbered" OR "router ID" OR remote-as OR BFD`,
	},
	"Layer-1-and-Switch-Ports/Quality-of-Service/RDMA-over-Converged-Ethernet-RoCE/": {
		name: "roce", query: `"nv set qos roce mode lossless" OR "enable roce in lossless mode"`,
	},
}

type networkPlanCitation struct {
	chunk         knowledge.RetrievedChunk
	applicability string
	referenceID   string
	topics        []networkPlanKnowledgeTopic
	domain        string
}

func (c networkPlanCitation) appliesTo(domain f.FabricPlanDecisionDomain, scope networkPlanAdviceScope) bool {
	if c.referenceID == "" {
		return scope.cumulus && c.domain == string(domain)
	}
	return slices.Contains(scope.architecture, c.referenceID) && slices.ContainsFunc(c.topics, func(topic networkPlanKnowledgeTopic) bool {
		return slices.Contains(scope.purposes, topic.purpose)
	})
}

func networkPlanKnowledge(ctx context.Context, library *knowledge.Service, pack uuid.UUID, architecturePurposes map[string]map[string]bool, domains map[string]bool) ([]networkPlanCitation, error) {
	sources, err := library.PlanningSources(ctx, pack)
	if err != nil {
		return nil, err
	}
	architectureURLs := map[string]string{}
	for _, ref := range kickoffskill.EngineeringCatalog().References {
		if len(architecturePurposes[ref.ReferenceId]) > 0 {
			for _, address := range ref.SourceUrls {
				architectureURLs[address] = ref.ReferenceId
			}
		}
	}
	type queryScope struct {
		topic       networkPlanKnowledgeTopic
		referenceID string
	}
	queries := []knowledge.PlanningQuery{}
	queryScopes := map[string]queryScope{}
	applicability := map[uuid.UUID]string{}
	const cumulusURL = "https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/"
	for _, source := range sources {
		applicability[source.Revision] = source.Applicability
		ref := architectureURLs[source.URL]
		// 这一版本的 GB200 参考以封存 PDF 发布，章节版本可以由目录中的网址命中。
		if len(architecturePurposes["gb200-nvl72"]) > 0 &&
			strings.HasPrefix(source.URL, "https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/_downloads/") &&
			strings.HasSuffix(source.URL, "/RA11338001-DSPGB200-ReferenceArch.pdf") {
			ref = "gb200-nvl72"
		}
		if ref != "" {
			for _, topic := range planningArchitectureTopics {
				if architecturePurposes[ref][topic.purpose] {
					key := ref + "/" + topic.name
					queryScopes[key] = queryScope{topic: topic, referenceID: ref}
					queries = append(queries, knowledge.PlanningQuery{Source: source.Revision, Query: topic.query, Topic: key})
				}
			}
		}
		if path, ok := strings.CutPrefix(source.URL, cumulusURL); ok {
			if topic, exists := planningCumulusTopics[path]; exists && domains[topic.name] {
				queryScopes[topic.name] = queryScope{topic: topic}
				queries = append(queries, knowledge.PlanningQuery{Source: source.Revision, Query: topic.query, Topic: topic.name})
			}
		}
	}
	if len(queries) == 0 {
		return nil, nil
	}
	chunks, err := library.PlanningSearch(ctx, pack, queries)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(chunks, func(i, j int) bool {
		first, next := chunks[i], chunks[j]
		if first.Topic != next.Topic {
			return first.Topic < next.Topic
		}
		heading := queryScopes[first.Topic].topic.heading
		match := func(section *string) bool {
			return heading != "" && section != nil && strings.Contains(strings.ToLower(*section), heading)
		}
		return match(first.Section) && !match(next.Section)
	})
	byID := map[uuid.UUID]int{}
	counts := map[string]int{}
	citations := []networkPlanCitation{}
	for _, chunk := range chunks {
		scope := queryScopes[chunk.Topic]
		limit := 2
		if scope.referenceID != "" {
			limit = 1
		}
		if counts[chunk.Topic] >= limit {
			continue
		}
		counts[chunk.Topic]++
		if i, exists := byID[chunk.ChunkId]; exists {
			citations[i].topics = append(citations[i].topics, scope.topic)
			continue
		}
		citation := networkPlanCitation{
			chunk: chunk.RetrievedChunk, applicability: applicability[chunk.SourceRevisionId],
			referenceID: scope.referenceID, topics: []networkPlanKnowledgeTopic{scope.topic},
		}
		if scope.referenceID == "" {
			citation.domain = scope.topic.name
		}
		byID[chunk.ChunkId] = len(citations)
		citations = append(citations, citation)
	}
	return citations, nil
}

func (s *Service) networkPlanAdvice(r *http.Request, actor iam.Principal, w f.FabricWorkspace, assets []cm.CmdbAsset, decisions *[]f.FabricPlanDecision, implementation *f.FabricImplementationPlan, language string, preps []f.FabricDevicePreparation, topology planningTopology) {
	if len(*decisions) == 0 {
		return
	}
	unavailable := func(message string) { implementation.AiStatus = "unavailable"; implementation.AiMessage = &message }
	if s.Gateway == nil {
		unavailable("AI 暂不可用，可继续选择现有配置方案并保存规划")
		return
	}
	coverage := map[uuid.UUID]f.FabricDevicePreparation{}
	for _, v := range preps {
		coverage[v.AssetId] = v
	}
	keys := []string{}
	profileSet := map[string]bool{}
	findingSet := map[string]bool{}
	architecturePurposes := map[string]map[string]bool{}
	cumulusDomains := map[string]bool{}
	scopes := map[string]networkPlanAdviceScope{}
	releaseReferences := planningArchitectureReferences(topology.ArchitectureModels)
	// 仅将当前端接覆盖的网络组带入本次实施编制。
	groupsInScope := map[string]bool{}
	for _, wire := range topology.connectionFacts {
		groupsInScope[wire.PlanningNetworkGroup] = true
	}
	approved := map[string]any{}
	if plan := topology.confirmedPlan; plan != nil {
		if plan.ComputeNetworks != nil {
			networks := []k.KickoffEffectiveComputeNetwork{}
			for _, network := range *plan.ComputeNetworks {
				if groupsInScope[network.NetworkGroup] && (topology.scope == nil || topology.scope.Purpose == planningCompute) {
					networks = append(networks, network)
				}
			}
			approved["compute_networks"] = networks
		}
		if plan.EffectiveNetworkRequirements != nil {
			requirements := []k.KickoffSiteNetworkRequirement{}
			for _, requirement := range *plan.EffectiveNetworkRequirements {
				if groupsInScope[requirement.NetworkGroup] && (topology.scope == nil || planningNetworkPurpose(string(requirement.Plane)) == string(topology.scope.Purpose)) {
					requirements = append(requirements, requirement)
				}
			}
			approved["effective_network_requirements"] = requirements
		}
	}
	contextGroups := []map[string]any{}
	for _, d := range *decisions {
		scope := planningReviewScope(d, implementation.ImplementationReview)
		planningDecisionArchitecture(&scope, d.AssetIds, topology, releaseReferences)
		scope.cumulus = slices.ContainsFunc(d.Options, planningCumulusProfile)
		scopes[d.DecisionKey] = scope
		keys = append(keys, d.DecisionKey)
		for _, p := range d.Options {
			profileSet[p.ProfileId.String()] = true
		}
		for _, code := range scope.findingCodes {
			findingSet[code] = true
		}
		for _, ref := range scope.architecture {
			if architecturePurposes[ref] == nil {
				architecturePurposes[ref] = map[string]bool{}
			}
			for _, purpose := range scope.purposes {
				architecturePurposes[ref][purpose] = true
			}
		}
		if scope.cumulus {
			cumulusDomains[string(d.Domain)] = true
		}
		ports, connections := 0, 0
		linkBreakdown := map[string]int{}
		for _, id := range d.AssetIds {
			v := coverage[id]
			ports += v.PortCount
			connections += v.ConnectionCount
			for key, count := range topology.DeviceLinks[id] {
				linkBreakdown[key] += count
			}
		}
		menu := []map[string]any{}
		for _, profile := range d.Options {
			menu = append(menu, map[string]any{"profile_id": profile.ProfileId, "revision": profile.Revision, "domain": profile.Domain, "adapter": profile.Adapter, "nos_version_prefix": profile.NosVersionPrefix})
		}
		contextGroups = append(contextGroups, map[string]any{
			"decision_key": d.DecisionKey, "domain": d.Domain, "model_name": d.ModelName,
			"role": d.Role, "plane_names": d.PlaneNames, "device_count": len(d.AssetIds),
			"registered_port_count": ports, "connection_endpoint_count": connections,
			"local_links_by_technology_purpose_and_peer": linkBreakdown,
			"network_group_keys":                         scope.groupKeys, "finding_codes": scope.findingCodes,
			"architecture_reference_ids": scope.architecture, "architecture_match": scope.architectureBy,
			"compatible_profiles": menu, "requirements": d.Requirements, "selection_source": d.SelectionSource,
			"chosen_profile_id": d.SelectedProfileId, "chosen_profile_revision": d.SelectedProfileRevision,
		})
	}
	profiles := []string{}
	for id := range profileSet {
		profiles = append(profiles, id)
	}
	sort.Strings(profiles)
	findingCodes := []string{}
	for code := range findingSet {
		findingCodes = append(findingCodes, code)
	}
	sort.Strings(findingCodes)
	networkGroups, findings := []map[string]any{}, []map[string]any{}
	if review := implementation.ImplementationReview; review != nil {
		if review.NetworkGroups != nil {
			for _, group := range *review.NetworkGroups {
				networkGroups = append(networkGroups, map[string]any{
					"group_key": group.GroupKey, "purpose": group.Purpose, "plane_id": group.PlaneId,
					"plane_name": group.PlaneName, "role": group.Role,
					"device_count": len(group.AssetIds), "connection_count": group.ConnectionCount,
				})
			}
		}
		for _, finding := range review.Checks {
			if !findingSet[string(finding.Code)] {
				continue
			}
			var count int
			if finding.ConnectionIds != nil {
				count = len(*finding.ConnectionIds)
			}
			findings = append(findings, map[string]any{
				"code": finding.Code, "group_key": finding.GroupKey, "domain": finding.Domain,
				"device_count": len(finding.AssetIds), "connection_count": count,
			})
		}
	}
	var pack *uuid.UUID
	var citations []networkPlanCitation
	if s.Knowledge != nil {
		var err error
		pack, err = s.Knowledge.ActiveRevision(r.Context())
		if err != nil {
			unavailable("已审核知识暂不可读取，可继续确定性规划")
			return
		}
		if pack != nil {
			citations, err = networkPlanKnowledge(r.Context(), s.Knowledge, *pack, architecturePurposes, cumulusDomains)
			if err != nil {
				unavailable("知识检索暂不可用，可继续确定性规划")
				return
			}
		}
	}
	chunks := []string{}
	allowedCitations := map[uuid.UUID]networkPlanCitation{}
	architecture, nos := []map[string]any{}, []map[string]any{}
	for _, citation := range citations {
		c := citation.chunk
		chunks = append(chunks, c.ChunkId.String())
		allowedCitations[c.ChunkId] = citation
		entry := map[string]any{
			"chunk_id": c.ChunkId, "title": c.Title, "section": c.Section,
			"version": c.DocumentVersion, "applicability": citation.applicability, "text": c.Text,
		}
		if citation.referenceID != "" {
			topics := []string{}
			for _, topic := range citation.topics {
				topics = append(topics, topic.name)
			}
			entry["reference_id"], entry["topics"] = citation.referenceID, topics
			architecture = append(architecture, entry)
		} else {
			entry["domain"] = citation.domain
			nos = append(nos, entry)
		}
	}
	models := map[uuid.UUID]map[string]any{}
	if catalog, ok := s.CMDB.(configurationCatalog); ok {
		ids := []uuid.UUID{}
		modelNames := map[uuid.UUID]*string{}
		for _, a := range assets {
			if a.ModelRevisionId != nil {
				if _, seen := modelNames[*a.ModelRevisionId]; !seen {
					ids = append(ids, *a.ModelRevisionId)
					modelNames[*a.ModelRevisionId] = a.ModelName
				}
			}
		}
		for start := 0; start < len(ids); start += 200 {
			if batch, err := catalog.ImportModelTemplates(r.Context(), actor, ids[start:min(start+200, len(ids))]); err == nil {
				for id, model := range batch {
					portCapabilities := map[string]int{}
					if model.PortTemplates != nil {
						for _, port := range *model.PortTemplates {
							signature := string(jsonBytes([]any{port.PortKind, port.Connector, port.SupportedSpeedBps, port.BreakoutModes}))
							portCapabilities[signature]++
						}
					}
					models[id] = map[string]any{"model_name": modelNames[id], "specification": model.Specification, "expected_port_capability_counts": portCapabilities}
				}
			}
		}
	}
	projectTargets := []f.FabricPlanAssignment{}
	for _, a := range implementation.Assignments {
		if a.Configuration != nil || a.PortDefaults != nil || a.DeviceTargets != nil || a.HostnameFromDeviceName != nil {
			projectTargets = append(projectTargets, a)
		}
	}
	input := map[string]any{
		"project_id": w.ProjectId, "workspace_revision": w.Revision, "cmdb_revision_id": w.CmdbRevisionId,
		"kickoff_release_id": w.KickoffReleaseId, "ip_plan_revision_id": w.IpPlanRevisionId,
		"device_count": len(assets), "fixed_connections": topology.Connections, "fixed_link_role_pairs": topology.Links,
		"decisions": contextGroups, "confirmed_planning": approved, "network_groups": networkGroups, "implementation_findings": findings,
		"release_architecture_models": topology.ArchitectureModels, "explicit_project_parameters": projectTargets,
		"kickoff_storage_networks": topology.storageNetworks,
		"model_capabilities":       models, "approved_architecture": architecture, "approved_nos": nos, "response_language": language,
	}
	var configSchemas map[string]any
	if b, err := configurationSchemas.ReadFile("configuration-profile-schema.json"); err == nil {
		_ = json.Unmarshal(b, &configSchemas)
	}
	result, e := s.Gateway.GenerateStructured(r.Context(), aigateway.Request{
		TenantID: *actor.TenantID, ProjectID: w.ProjectId, ActorID: actor.UserID,
		OperationID: uuid.New(), Task: "fabric.planning", PackRevision: pack,
		PromptVersion: skill.NetworkPlanVersion, SkillVersion: skill.NetworkPlanVersion, SchemaVersion: skill.NetworkPlanVersion,
		Prompt: skill.NetworkPlanPrompt, Schema: skill.NetworkPlanSchema(keys, profiles, chunks, findingCodes, configSchemas), Context: jsonBytes(input),
	})
	if e != nil {
		unavailable("AI 建议未完成：" + e.Error() + "；已有规划候选仍可选择和保存")
		return
	}
	var candidate struct {
		Decisions []struct {
			Applicability          string                        `json:"applicability"`
			HostnameFromDeviceName *bool                         `json:"hostname_from_device_name"`
			PortSelectionSource    *string                       `json:"port_selection_source"`
			Configuration          *f.FabricNetworkConfiguration `json:"configuration"`
			PortDefaults           *f.FabricPortSettings         `json:"port_defaults"`
			DecisionKey            string                        `json:"decision_key"`
			ProfileId              *uuid.UUID                    `json:"profile_id"`
			ProfileRevision        *int                          `json:"profile_revision"`
			Recommendation         string                        `json:"recommendation"`
			KnowledgeChunkIds      []uuid.UUID                   `json:"knowledge_chunk_ids"`
			FindingCodes           []string                      `json:"finding_codes"`
		} `json:"decisions"`
	}
	if e = json.Unmarshal(result.JSON, &candidate); e != nil || len(candidate.Decisions) != len(keys) {
		unavailable("AI 建议格式无效，保留确定性候选")
		return
	}
	byKey := map[string]int{}
	for i, d := range *decisions {
		byKey[d.DecisionKey] = i
	}
	seen := map[string]bool{}
	advice := []f.FabricPlanAdvice{}
	proposed := append([]f.FabricPlanDecision{}, (*decisions)...)
	used := map[uuid.UUID]bool{}
	explicitTargets := f.FabricPlan{Implementation: implementation}
	for _, v := range candidate.Decisions {
		index, ok := byKey[v.DecisionKey]
		if !ok || seen[v.DecisionKey] || len([]rune(v.Recommendation)) > 300 || len(v.KnowledgeChunkIds) > 3 {
			unavailable("AI 引用了范围外的规划选项，保留确定性候选")
			return
		}
		seen[v.DecisionKey] = true
		d := &proposed[index]
		scope := scopes[d.DecisionKey]
		inScope, hasNOS := true, false
		for _, id := range v.KnowledgeChunkIds {
			citation, exists := allowedCitations[id]
			if !exists {
				unavailable("AI 引用了未提供的知识，保留确定性候选")
				return
			}
			inScope = inScope && citation.appliesTo(d.Domain, scope)
			hasNOS = hasNOS || citation.referenceID == ""
		}
		if !inScope {
			continue
		}
		if v.Applicability != "applicable" && v.Applicability != "requires_input" && v.Applicability != "not_applicable" {
			unavailable("AI未完整说明配置域适用性")
			return
		}
		classification := f.FabricPlanDecisionApplicability(v.Applicability)
		// 适用设备集合来自固定项目事实；模型的分歧进入建议。
		if v.Applicability != "not_applicable" {
			d.Applicability = &classification
		}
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
		applicability := f.FabricPlanAdviceApplicability(v.Applicability)
		item := f.FabricPlanAdvice{DecisionKey: v.DecisionKey, Recommendation: strings.TrimSpace(v.Recommendation), KnowledgeChunkIds: append([]uuid.UUID{}, v.KnowledgeChunkIds...), Applicability: &applicability}
		citedFindings := []string{}
		for _, code := range v.FindingCodes {
			if slices.Contains(scope.findingCodes, code) && !slices.Contains(citedFindings, code) {
				citedFindings = append(citedFindings, code)
			}
			if len(citedFindings) == 10 {
				break
			}
		}
		if len(citedFindings) > 0 {
			item.FindingCodes = &citedFindings
		}
		if v.Applicability != "not_applicable" {
			if d.Domain == "baseline" {
				item.HostnameFromDeviceNameSuggestion = v.HostnameFromDeviceName
			}
			if d.Domain == "port" && v.PortSelectionSource != nil && *v.PortSelectionSource == "confirmed_connections" {
				selector := f.FabricPlanAdvicePortSelectionSourceSuggestion("confirmed_connections")
				item.PortSelectionSourceSuggestion = &selector
			}
			// 编制建议只接受同域 NOS 文档支持的参数，现场值另核对项目来源。
			for _, profile := range d.Options {
				if !hasNOS {
					break
				}
				if d.SelectedProfileId == nil || profile.ProfileId != *d.SelectedProfileId || d.SelectedProfileRevision == nil || profile.Revision != *d.SelectedProfileRevision {
					continue
				}
				if !planningCumulusProfile(profile) {
					break
				}
				if v.Configuration != nil {
					normalized := planningConfigurationProposal(*v.Configuration)
					// 端口 ID 由已确认端接选择，模型只建议共享端口参数。
					normalized.Ports = nil
					v.Configuration = &normalized
				}
				if v.Configuration != nil && validateConfigurationDomain(string(d.Domain), *v.Configuration) == nil && planningProposalSiteValues(*v.Configuration, d.Options, explicitTargets, d.DecisionKey) {
					body := f.FabricConfigProfileWrite{Name: profile.Name, Domain: f.FabricConfigProfileWriteDomain(profile.Domain), Adapter: f.FabricConfigProfileWriteAdapter(profile.Adapter), NosVersionPrefix: profile.NosVersionPrefix, ModelRevisionIds: profile.ModelRevisionIds, Roles: profile.Roles, Target: *v.Configuration, ChangeNote: "AI规划候选", ExpectedRevision: profile.Revision}
					if validateConfiguration("profile", body) == nil {
						item.ConfigurationSuggestion = v.Configuration
					}
				}
				if d.Domain == "port" && v.PortDefaults != nil {
					body := f.FabricConfigProfileWrite{Name: profile.Name, Domain: "port", Adapter: f.FabricConfigProfileWriteAdapter(profile.Adapter), NosVersionPrefix: profile.NosVersionPrefix, ModelRevisionIds: profile.ModelRevisionIds, Roles: profile.Roles, Target: f.FabricNetworkConfiguration{}, PortDefaults: v.PortDefaults, ChangeNote: "AI端口策略候选", ExpectedRevision: profile.Revision}
					if validateConfiguration("profile", body) == nil {
						item.PortDefaultsSuggestion = v.PortDefaults
					}
				}
				break
			}
		}
		if item.Recommendation != "" || item.ConfigurationSuggestion != nil || item.PortDefaultsSuggestion != nil ||
			item.HostnameFromDeviceNameSuggestion != nil || item.PortSelectionSourceSuggestion != nil {
			advice = append(advice, item)
			for _, id := range item.KnowledgeChunkIds {
				used[id] = true
			}
		}
	}
	*decisions = proposed
	implementation.Advice = advice
	implementation.AiStatus = "applied"
	for _, citation := range citations {
		c := citation.chunk
		if used[c.ChunkId] {
			implementation.References = append(implementation.References, f.FabricKnowledgeReference{
				ChunkId: c.ChunkId, SourceRevisionId: c.SourceRevisionId, Title: c.Title,
				Section: c.Section, CanonicalUrl: c.CanonicalURL, ContentHash: c.ContentHash,
			})
		}
	}
}

// 防止把模型补出的现场地址/身份当成资料已有值；通用工程策略仍可由AI提出。
func planningProposalSiteValues(value f.FabricNetworkConfiguration, profiles []f.FabricConfigProfile, explicit f.FabricPlan, key string) bool {
	// 接入模式和 VLAN ID 都是逐端口项目意图，由实施人员确认录入。
	if value.Ports != nil && slices.ContainsFunc(*value.Ports, func(port f.FabricPortConfig) bool { return port.Switchport != nil }) {
		return false
	}
	sources := []f.FabricNetworkConfiguration{}
	_ = profiles // Profile示例不是项目现场参数的权威来源。
	if explicit.Implementation != nil {
		for _, a := range explicit.Implementation.Assignments {
			if a.DecisionKey == key && a.Configuration != nil {
				sources = append(sources, *a.Configuration)
			}
		}
	}
	if value.Baseline != nil {
		v := value.Baseline
		if v.Hostname != nil {
			return false
		}
		for _, field := range []string{"dns_servers", "ntp_servers"} {
			var raw map[string]any
			_ = json.Unmarshal(jsonBytes(v), &raw)
			if want, exists := raw[field]; exists {
				found := false
				for _, source := range sources {
					var known map[string]any
					_ = json.Unmarshal(jsonBytes(source.Baseline), &known)
					if string(jsonBytes(known[field])) == string(jsonBytes(want)) {
						found = true
					}
				}
				if !found {
					return false
				}
			}
		}
	}
	if value.Routing != nil {
		for _, source := range sources {
			if source.Routing != nil && string(jsonBytes(source.Routing)) == string(jsonBytes(value.Routing)) {
				return true
			}
		}
		return false
	}
	return true
}
