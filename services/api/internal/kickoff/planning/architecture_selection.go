package planning

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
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
			r.ComputeArchitectureId, r.ComputeReference, r.ComputePattern = nil, nil, nil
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

func architectureOptions(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, includePreview bool) []c.KickoffComputeArchitectureChoice {
	in = architectureAlternativesInput(WithoutDraftAccessGrouping(in), group)
	hosts := []c.KickoffInteractiveDeviceGroup{}
	nodes := 0
	for _, device := range in.DeviceGroups {
		if value(device.NetworkGroup) == group && device.Quantity > 0 && device.AssetType != "compute_tray" &&
			usesGPUFabric(device.AssetType, hostPlanningRole(device)) {
			hosts = append(hosts, device)
			nodes += device.Quantity
		}
	}
	if len(hosts) == 0 || scheduledComputeGroups(in)[group] {
		return nil
	}
	proposal := RecommendComputeProposal(in, models)
	preferred := deviceGroupReference(proposal, group, in, models)
	var out []c.KickoffComputeArchitectureChoice
	for _, ref := range exactSUReferences(in, models, group, hosts, skill.EngineeringCatalog(), true) {
		for _, option := range referenceWiringOptions(in, group, nodes, ref, hosts[0], models) {
			base := ReferencePlan{Key: engineeringSolutionKey, Input: in, Proposal: proposal}
			design := withGroupWiring(base, option, models)
			req := networkRequirements(design.Input.SiteConstraints)[networkRequirementKey{group, "compute"}]
			tech := string(value(req.ComputeTechnology))
			id := architectureID(group, ref.ReferenceId, option.pattern, tech, string(option.wiring))
			sized, findings := architectureSizing(in, group, models, design)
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
		out = rubinReferenceOptions(in, group, nodes, hosts, models)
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

func rubinReferenceOptions(in c.KickoffInteractiveInput, group string, racks int, hosts []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffComputeArchitectureChoice {
	// Published Vera Rubin NVL72 product identity in the CMDB seed and release.
	rubin := uuid.MustParse("8992dfd6-bcfa-436b-92df-4a45335ace43")
	if slices.ContainsFunc(hosts, func(g c.KickoffInteractiveDeviceGroup) bool {
		return g.AssetType != "rack_scale_system" || models[value(g.ModelRevisionId)].ModelId != rubin
	}) || in.NetworkTechnology == "infiniband" {
		return nil
	}
	conditional := func(ref, pattern, url, message string, size int) c.KickoffComputeArchitectureChoice {
		id := architectureID(group, ref, pattern, "roce", "")
		return c.KickoffComputeArchitectureChoice{
			ArchitectureId: &id, PatternId: pattern, Technology: "roce", Feasible: ptr(false),
			Reference: c.KickoffEngineeringReference{ReferenceId: ref, FormFactor: "rack_scale_system", Version: "2026-12",
				Platforms: []string{}, PatternIds: []string{pattern}, ScalableUnitKind: "rack", ScalableUnitSize: size, SourceUrls: []string{url}},
			Findings: ptr([]c.KickoffPlanningIssue{issue("network", "RUBIN_REFERENCE_CONDITIONAL", group, message, 1)}),
		}
	}
	ncp := conditional("vera-rubin-nvl72-ncp", "ethernet-octal-plane", "https://docs.nvidia.com/dsx",
		"需 OEM 的精确型号、CPO 或光模块端口与 Shuffle 通道表 / Requires exact OEM configuration, CPO or optic port data, and shuffle channel schedule", 14)
	if racks > 27 {
		return []c.KickoffComputeArchitectureChoice{ncp}
	}
	enterprise := conditional("vera-rubin-nvl72-enterprise", "ethernet-dual-plane",
		"https://docs.nvidia.com/reference-architectures/vera-rubin-nvl72-ai-factory/overview",
		"参考支持双平面直连，本地生成器尚缺该型号的精确接线规则 / The reference supports direct dual-plane wiring; an exact model-specific wiring rule is still required", 3)
	if racks >= 14 {
		return []c.KickoffComputeArchitectureChoice{enterprise, ncp}
	}
	return []c.KickoffComputeArchitectureChoice{enterprise}
}

func deviceGroupReference(p c.KickoffEngineeringProposal, group string, in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) string {
	return matchComputeRecipes(p, in.DeviceGroups, models, in.SiteConstraints)[group].reference
}

func ValidateArchitectureSelections(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) error {
	for _, req := range value(value(in.SiteConstraints).NetworkRequirements) {
		if req.ComputeArchitectureId == nil {
			continue
		}
		expected := architectureID(req.NetworkGroup, value(req.ComputeReference), string(value(req.ComputePattern)), string(value(req.ComputeTechnology)), string(value(req.AccessWiring)))
		options := architectureOptions(in, req.NetworkGroup, models, false)
		if expected != *req.ComputeArchitectureId || !slices.ContainsFunc(options, func(option c.KickoffComputeArchitectureChoice) bool {
			return value(option.ArchitectureId) == expected && value(option.Feasible)
		}) {
			return fmt.Errorf("%s: 当前设备或工程条件已变化，请在网络连接要求中重新确认方案 / Confirm the architecture again in Network Requirements", req.NetworkGroup)
		}
	}
	return nil
}
