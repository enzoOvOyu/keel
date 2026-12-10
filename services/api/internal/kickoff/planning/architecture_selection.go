package planning

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func architectureID(group, reference, pattern, technology, wiring string) string {
	payload, _ := json.Marshal([]string{group, reference, pattern, technology, wiring})
	digest := sha256.Sum256(payload)
	return fmt.Sprintf("architecture-%x", digest[:12])
}

func architectureAlternativesInput(in c.KickoffInteractiveInput, group string) c.KickoffInteractiveInput {
	site := value(in.SiteConstraints)
	requirements := slices.Clone(value(site.NetworkRequirements))
	for i := range requirements {
		r := &requirements[i]
		if r.NetworkGroup == group && r.Plane == "compute" && r.ComputeReference != nil {
			r.ComputeArchitectureId, r.ComputeReference, r.ComputePattern, r.ConfirmedDesign = nil, nil, nil, nil
			if value(r.ComputeTechnology) != c.KickoffGroupEthernet {
				r.ComputeTechnology = nil
			}
			r.AccessWiring, r.AccessGroupNodes, r.CompactReferenceSu = nil, nil, nil
		}
	}
	site.NetworkRequirements = &requirements
	in.SiteConstraints = &site
	return in
}

func architectureSizing(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, design ReferencePlan) (c.KickoffInteractiveInput, []c.KickoffPlanningIssue) {
	design.Input, _ = ApplyReferenceRequirements(design.Input, design.Proposal, models)
	var modeIssues []c.KickoffPlanningIssue
	design.Input, modeIssues = ApplyProposalModes(design.Input, design.Proposal, models)
	design.Input = ApplyWiringLayout(design.Input, design.Proposal, models)
	sized, sizing := SizeSwitches(design.Input, design.Proposal, models)
	var findings []c.KickoffPlanningIssue
	for _, finding := range append(modeIssues, sizing...) {
		if finding.Detail != nil && finding.Detail.NetworkGroup != nil && *finding.Detail.NetworkGroup != group {
			continue
		}
		switch finding.Code {
		case "PORT_MODE_NOT_IN_MODEL", "COMPUTE_SWITCH_MODEL_REQUIRED":
			findings = append(findings, finding)
		case "SWITCH_QUANTITY_RECOMMENDED":
			// The checked plan keeps the BOM inventory. A recommendation cannot
			// silently add a switch or present its capacity as already available.
			role := finding.Subject
			if _, name, scoped := strings.Cut(finding.Subject, "/"); scoped {
				role = name
			}
			if role == "leaf" || role == "spine" || role == "super_spine" {
				findings = append(findings, finding)
			}
		}
	}
	for _, finding := range ValidateResources(in, models) {
		if finding.Severity == "error" {
			findings = append(findings, finding)
		}
	}
	return sized, findings
}

// 只核对本网络组实际计算端口已指定的模块。BOM 数量仍用于齐套和备件计算。
func architectureOpticFindings(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, group string, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffPlanningIssue {
	choices := value(in.OpticChoices)
	if len(choices) == 0 {
		return nil
	}
	in.DeviceGroups = slices.DeleteFunc(slices.Clone(in.DeviceGroups), func(g c.KickoffInteractiveDeviceGroup) bool {
		return value(g.NetworkGroup) != group
	})
	groupKeys := make(map[string]bool, len(in.DeviceGroups))
	for _, d := range in.DeviceGroups {
		groupKeys[url.QueryEscape(d.GroupKey)] = true
	}
	var catalog []cm.CmdbModelRevision
	kinds := make(ModelKinds)
	hasScopedChoice := false
	for key, id := range choices {
		deviceGroup, _, _ := strings.Cut(key, "/")
		if !groupKeys[deviceGroup] && !strings.HasPrefix(key, "business/compute_") {
			continue
		}
		hasScopedChoice = true
		if model, ok := models[id]; ok {
			catalog = append(catalog, model)
			kinds[id] = "optic"
		}
	}
	if !hasScopedChoice {
		return nil
	}
	index := makeCableIndex(catalog, kinds)
	devices, _ := planningDevices(in, models, Policy(in))
	endpoints := make(map[string]device, len(devices))
	for _, d := range devices {
		endpoints[d.key] = d
	}
	connections, _ := networkWithSite(devices, proposal, in.SiteConstraints)
	seen := map[string]bool{}
	var findings []c.KickoffPlanningIssue
	for _, link := range connections {
		if link.plane != "compute" {
			continue
		}
		link = cableLinkProfile(link)
		for _, end := range []struct {
			deviceKey string
			port      cm.CmdbPortTemplate
		}{{link.a, link.ap}, {link.b, link.bp}} {
			d := endpoints[end.deviceKey]
			profile := index.profile(d, end.port, link)
			key := profile.key()
			id := choices[key]
			business := opticBusinessKey(linkApplication(link, endpoints[link.a], endpoints[link.b]), d)
			if pinned := choices[business]; pinned != uuid.Nil {
				id = pinned
				key = business + "/" + key
			}
			if id == uuid.Nil || seen[key] {
				continue
			}
			seen[key] = true
			if !slices.ContainsFunc(index.endpointOptics(end.port, int64(profile.rate), profile.tech, profile.shell), func(candidate cm.CmdbModelRevision) bool {
				return candidate.ModelRevisionId == id
			}) {
				finding := issue("network", "ARCHITECTURE_OPTIC_MISMATCH", d.group,
					"本组选定光模块与计算端口不匹配，请在光模块选型中更换或恢复自动匹配 / The selected optic does not fit this compute port profile. Replace it or restore automatic selection", 1)
				finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute"), GroupKeys: ptr([]string{d.group}), ModelRevisionId: &id}
				findings = append(findings, finding)
			}
		}
	}
	return findings
}

func architectureHosts(in c.KickoffInteractiveInput, group string) ([]c.KickoffInteractiveDeviceGroup, int) {
	hosts := []c.KickoffInteractiveDeviceGroup{}
	nodes := 0
	for _, device := range in.DeviceGroups {
		if value(device.NetworkGroup) == group && device.Quantity > 0 && device.AssetType != "compute_tray" &&
			usesGPUFabric(device.AssetType, hostPlanningRole(device)) {
			hosts = append(hosts, device)
			nodes += device.Quantity
		}
	}
	return hosts, nodes
}

func hasDocumentNodes(hosts []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) bool {
	return slices.ContainsFunc(hosts, func(g c.KickoffInteractiveDeviceGroup) bool {
		return skill.RequiresNodeProgram(models[value(g.ModelRevisionId)])
	})
}

// ArchitectureReferenceTargets identifies document queries from the exact BOM.
// It does not size equipment or construct a candidate.
func ArchitectureReferenceTargets(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffEffectiveComputeNetwork {
	in = architectureAlternativesInput(WithoutDraftAccessGrouping(in), group)
	hosts, nodes := architectureHosts(in, group)
	if len(hosts) == 0 {
		return nil
	}
	if reference, ok := hgxNcpMatch(matrixReferenceMatches(in, group, nodes, hosts, models)); ok {
		return []c.KickoffEffectiveComputeNetwork{{NetworkGroup: group, ReferenceId: reference.Reference.ReferenceId,
			PatternId: reference.PatternId, Technology: "roce"}}
	}
	if hasDocumentNodes(hosts, models) {
		return nil
	}
	var targets []c.KickoffEffectiveComputeNetwork
	for _, ref := range exactSUReferences(in, models, group, hosts, skill.EngineeringCatalog(), true) {
		pattern := value(ref.RecommendedComputePattern)
		technology := "roce"
		if pattern == "ib-rail-leaf-spine" {
			technology = "infiniband"
		}
		targets = append(targets, c.KickoffEffectiveComputeNetwork{NetworkGroup: group, ReferenceId: ref.ReferenceId,
			PatternId: pattern, Technology: c.KickoffEffectiveComputeNetworkTechnology(technology)})
	}
	for _, entry := range matrixReferenceMatches(in, group, nodes, hosts, models) {
		targets = append(targets, c.KickoffEffectiveComputeNetwork{NetworkGroup: group, ReferenceId: entry.Reference.ReferenceId,
			PatternId: entry.PatternId, Technology: c.KickoffEffectiveComputeNetworkTechnology(entry.Technology)})
	}
	return targets
}

func architectureOptions(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, includePreview bool, supported ...[]string) []c.KickoffComputeArchitectureChoice {
	in = architectureAlternativesInput(WithoutDraftAccessGrouping(in), group)
	hosts, nodes := architectureHosts(in, group)
	allows := func(id string) bool {
		return len(supported) == 0 || slices.Contains(supported[0], id)
	}
	if len(hosts) == 0 {
		return nil
	}
	if reference, ok := hgxNcpMatch(matrixReferenceMatches(in, group, nodes, hosts, models)); ok {
		if !allows(reference.Reference.ReferenceId) {
			return nil
		}
		return hgxNcpOptions(in, group, nodes, reference, models)
	}
	if hasDocumentNodes(hosts, models) {
		return nil
	}
	if scheduledComputeGroups(in)[group] {
		options := matrixArchitectureOptions(in, group, nodes, hosts, models, allows)
		return slices.DeleteFunc(options, func(o c.KickoffComputeArchitectureChoice) bool {
			return o.ReferenceSizing == nil && o.ReferenceLayout == nil
		})
	}
	proposal := RecommendComputeProposal(in, models)
	preferred := deviceGroupReference(proposal, group, in, models)
	var out []c.KickoffComputeArchitectureChoice
	for _, ref := range exactSUReferences(in, models, group, hosts, skill.EngineeringCatalog(), true) {
		if !allows(ref.ReferenceId) {
			continue
		}
		for _, option := range referenceWiringOptions(in, group, nodes, ref, hosts[0], models) {
			base := ReferencePlan{Key: engineeringSolutionKey, Input: in, Proposal: proposal}
			design := withGroupWiring(base, option, models)
			req := networkRequirements(design.Input.SiteConstraints)[networkRequirementKey{group, "compute"}]
			tech := string(value(req.ComputeTechnology))
			id := architectureID(group, ref.ReferenceId, option.pattern, tech, string(option.wiring))
			sized, findings := architectureSizing(in, group, models, design)
			if len(findings) == 0 {
				findings = append(findings, architectureOpticFindings(sized, design.Proposal, group, models)...)
			}
			for _, material := range value(in.MaterialDemands) {
				if _, exists := models[material.ModelRevisionId]; !exists {
					label := value(material.Label)
					if label == "" {
						label = material.ModelRevisionId.String()
					}
					findings = append(findings, issue("model", "ARCHITECTURE_MATERIAL_MODEL_REQUIRED", label,
						"物料修订不可用，请在设备需求中重新选择 / Select an available material revision in Device Demand", 1))
				}
			}
			if value(req.MinimumNodeAccessGbps) > 0 && option.rule != nil {
				lanes := len(option.rule.RailPortPaths)
				if !option.rule.NativeRailPorts {
					lanes *= 2
				}
				rate := int64(lanes) * int64(option.rule.LaneRateBps) / 1_000_000_000
				if rate > 0 && rate < int64(value(req.MinimumNodeAccessGbps)) {
					findings = append(findings, issue("network", "ARCHITECTURE_NODE_ACCESS_LIMIT", group,
						fmt.Sprintf("参考的单节点单向线速上限为 %d Gbps，低于项目目标 / Reference one-way line rate of %d Gbps per node is below the project target", rate, rate), 1))
				}
			}
			if !slices.ContainsFunc(sized.DeviceGroups, func(g c.KickoffInteractiveDeviceGroup) bool {
				return value(g.NetworkGroup) == group && switchGroupRole(g) == "leaf" && g.Quantity > 0 &&
					supportsSUSwitch(option.rule, g, models[value(g.ModelRevisionId)])
			}) && !slices.ContainsFunc(findings, func(f c.KickoffPlanningIssue) bool { return f.Code == "COMPUTE_SWITCH_MODEL_REQUIRED" }) {
				findings = append(findings, issue("network", "COMPUTE_LEAF_REQUIRED", group,
					"请在设备需求中选择兼容的计算 Leaf 及数量 / Add compatible compute leaf switches in Device Demand", 1))
			}
			choice := c.KickoffComputeArchitectureChoice{
				ArchitectureId: &id, Reference: ref, PatternId: option.pattern, Technology: c.KickoffComputeArchitectureChoiceTechnology(tech),
				Feasible: ptr(len(findings) == 0),
			}
			if len(findings) > 0 {
				choice.Findings = &findings
			}
			if option.wiring != "" {
				choice.AccessWiring = ptr(c.KickoffComputeArchitectureChoiceAccessWiring(option.wiring))
			}
			if includePreview {
				groups := slices.DeleteFunc(slices.Clone(sized.DeviceGroups), func(g c.KickoffInteractiveDeviceGroup) bool {
					return value(g.NetworkGroup) != group || g.Quantity <= 0
				})
				choice.DeviceGroups = &groups
				// Use the exact same wiring and required modes, including the
				// role assignments and spare allocations computed by sizing.
				choice.Preview = ptr(networkLinkPreview(sized, group, models, &design.Proposal))
			}
			out = append(out, choice)
		}
	}
	if len(out) == 0 {
		out = matrixArchitectureOptions(in, group, nodes, hosts, models, allows)
	}
	slices.SortStableFunc(out, func(a, b c.KickoffComputeArchitectureChoice) int {
		if value(a.Feasible) != value(b.Feasible) {
			if value(a.Feasible) {
				return -1
			}
			return 1
		}
		if a.Reference.ReferenceId != b.Reference.ReferenceId {
			if a.Reference.ReferenceId == preferred {
				return -1
			}
			if b.Reference.ReferenceId == preferred {
				return 1
			}
		}
		return 0
	})
	return out
}

func matrixReferenceMatches(in c.KickoffInteractiveInput, group string, nodes int, hosts []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffComputeArchitectureChoice {
	first := hosts[0]
	model := models[value(first.ModelRevisionId)]
	if slices.ContainsFunc(hosts, func(host c.KickoffInteractiveDeviceGroup) bool {
		other := models[value(host.ModelRevisionId)]
		return host.AssetType != first.AssetType || other.ModelId != model.ModelId || other.VariantId != model.VariantId
	}) {
		return nil
	}
	technology := string(in.NetworkTechnology)
	if req := networkRequirements(in.SiteConstraints)[networkRequirementKey{group, "compute"}]; req.ComputeTechnology != nil {
		technology = string(*req.ComputeTechnology)
	}
	choices := skill.MatchingHardwareReferences(model.ModelId, model.VariantId, first.AssetType, nodes, technology)
	return slices.DeleteFunc(choices, func(c c.KickoffComputeArchitectureChoice) bool {
		return c.Reference.ReferenceId == rubinNCPReference && nodes < rubinRacksPerSU
	})
}

func matrixArchitectureOptions(in c.KickoffInteractiveInput, group string, nodes int, hosts []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision, allows func(string) bool) []c.KickoffComputeArchitectureChoice {
	options := slices.DeleteFunc(matrixReferenceMatches(in, group, nodes, hosts, models), func(option c.KickoffComputeArchitectureChoice) bool {
		return !allows(option.Reference.ReferenceId)
	})
	for i := range options {
		option := &options[i]
		option.ArchitectureId = ptr(architectureID(group, option.Reference.ReferenceId, option.PatternId, string(option.Technology), ""))
		if option.ReferenceLayout != nil {
			findings := value(option.Findings)
			findings[0].Code = "RUBIN_NCP_PHYSICAL_WIRING_REQUIRED"
			groups := slices.DeleteFunc(slices.Clone(in.DeviceGroups), func(g c.KickoffInteractiveDeviceGroup) bool { return value(g.NetworkGroup) != group })
			option.DeviceGroups = &groups
			if scheduledComputeGroups(in)[group] {
				scoped := setRubinDesignGroup(in, group, *option)
				if err := qualifyLayoutSchedule(scoped, group, *option, models); err != nil {
					findings[0].Code, findings[0].Message = "COMPUTE_SCHEDULE_INVALID", err.Error()
				} else {
					option.Feasible, option.Findings = ptr(true), nil
				}
			}
		}
	}
	return rubinNCPArchitectureOptions(in, group, nodes, options, models)
}

func deviceGroupReference(p c.KickoffEngineeringProposal, group string, in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) string {
	return matchComputeRecipes(p, in.DeviceGroups, models, in.SiteConstraints)[group].reference
}

func ValidateArchitectureSelections(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, evaluated ...c.KickoffPlanningReferenceChoices) error {
	byGroup := make(map[string][]c.KickoffComputeArchitectureChoice, len(evaluated))
	for _, item := range evaluated {
		byGroup[item.NetworkGroup] = item.Choices
		if !slices.ContainsFunc(item.Choices, SelectableArchitecture) {
			for _, choice := range item.Choices {
				if findings := value(choice.Findings); len(findings) > 0 {
					return fmt.Errorf("%s: %s", item.NetworkGroup, findings[0].Message)
				}
			}
			return fmt.Errorf("%s: 目前没有可展开的计算网接线方案 / No executable compute wiring design", item.NetworkGroup)
		}
	}

	// A matrix-bound node fabric has no independent generic wiring prescription.
	checked := map[string]bool{}
	requirements := networkRequirements(in.SiteConstraints)
	for _, g := range in.DeviceGroups {
		key := value(g.NetworkGroup)
		if checked[key] || !usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
			continue
		}
		checked[key] = true
		hosts, _ := architectureHosts(in, key)
		if hasDocumentNodes(hosts, models) {
			req := requirements[networkRequirementKey{key, "compute"}]
			if req.ConfirmedDesign == nil || !skill.IsNodeFabricReference(value(req.ComputeReference)) {
				return fmt.Errorf("%s：请在网络连接要求中确认本期 NCP 接线方案", key)
			}
		}
	}
	for _, req := range value(value(in.SiteConstraints).NetworkRequirements) {
		if req.ComputeArchitectureId == nil {
			continue
		}
		expected := architectureID(req.NetworkGroup, value(req.ComputeReference), string(value(req.ComputePattern)), string(value(req.ComputeTechnology)), string(value(req.AccessWiring)))
		if expected == *req.ComputeArchitectureId || value(req.ComputeReference) == rubinNCPReference || skill.IsNodeFabricReference(value(req.ComputeReference)) {
			options := byGroup[req.NetworkGroup]
			if options == nil {
				options = architectureOptions(in, req.NetworkGroup, models, false)
			}
			i := slices.IndexFunc(options, func(option c.KickoffComputeArchitectureChoice) bool {
				return value(option.ArchitectureId) == *req.ComputeArchitectureId &&
					option.Reference.ReferenceId == value(req.ComputeReference) && option.PatternId == string(value(req.ComputePattern)) &&
					string(option.Technology) == string(value(req.ComputeTechnology))
			})
			if i >= 0 {
				if SelectableArchitecture(options[i]) {
					continue
				}
				if findings := value(options[i].Findings); len(findings) > 0 {
					return fmt.Errorf("%s: %s", req.NetworkGroup, findings[0].Message)
				}
			}
		}
		return fmt.Errorf("%s: 当前设备或工程条件已变化，请在网络连接要求中重新确认方案 / Confirm the architecture again in Network Requirements", req.NetworkGroup)
	}
	return nil
}
