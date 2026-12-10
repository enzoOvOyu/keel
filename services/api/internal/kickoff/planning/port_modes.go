package planning

import (
	"fmt"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
	"net/url"
	"slices"
	"sort"
	"strings"
)

const planningModePath = "/planning-mode/"

// 同一个型号修订在不同设备组可以有不同的规划分拆端口；索引复用实际生效的模板。
type planningPortIndex map[*[]cm.CmdbPortTemplate]map[string]cm.CmdbPortTemplate

func (index planningPortIndex) lookup(model cm.CmdbModelRevision, name string) cm.CmdbPortTemplate {
	if model.PortTemplates == nil {
		return cm.CmdbPortTemplate{}
	}
	ports := index[model.PortTemplates]
	if ports == nil {
		ports = make(map[string]cm.CmdbPortTemplate, len(*model.PortTemplates))
		for _, port := range Slots(model, "all") {
			// 同名模板沿用已有自然排序中靠后的条目。
			ports[port.Name] = port
		}
		index[model.PortTemplates] = ports
	}
	return ports[name]
}

// Mode expansion is an ephemeral project plan. Published model cages and installed
// breakout state are never changed; exact catalog alternatives supply every lane.
func planningModel(g c.KickoffInteractiveDeviceGroup, m cm.CmdbModelRevision) (cm.CmdbModelRevision, []c.KickoffPlanningIssue) {
	if len(value(g.PortModes)) == 0 {
		return m, nil
	}
	selected := map[string]string{}
	for _, choice := range value(g.PortModes) {
		selected[choice.TemplatePath] = choice.ModeName
	}
	modes := map[string]cm.CmdbBreakoutMode{}
	disabled := map[string]bool{}
	issues := []c.KickoffPlanningIssue{}
	for _, p := range value(m.PortTemplates) {
		name, ok := selected[p.TemplatePath]
		if !ok {
			continue
		}
		for _, mode := range value(p.BreakoutModes) {
			if mode.ModeName == name && mode.ChildCount > 0 && mode.ChildSpeedBps > 0 {
				modes[p.TemplatePath] = mode

				break
			}
		}
	}
	selectedPaths := []string{}
	for path := range selected {
		selectedPaths = append(selectedPaths, path)
	}
	sort.Strings(selectedPaths)
	for _, path := range selectedPaths {
		if _, ok := modes[path]; !ok {
			issues = append(issues, issue("network", "PORT_MODE_NOT_IN_MODEL", g.GroupKey+"/"+path, "所选端口模式不在绑定型号修订中；保留其他可规划端口 / Selected mode absent from pinned model", 1))
		}
	}
	paths := []string{}
	for path := range modes {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	active := map[string]cm.CmdbBreakoutMode{}
	for _, path := range paths {
		if disabled[path] {
			continue
		}
		mode := modes[path]
		active[path] = mode
		for _, excluded := range mode.RequiresDisabledTemplatePaths {
			disabled[excluded] = true
		}
	}
	ports := []cm.CmdbPortTemplate{}
	for _, p := range value(m.PortTemplates) {
		if disabled[p.TemplatePath] {
			continue
		}
		if _, ok := selected[p.TemplatePath]; !ok {
			ports = append(ports, p)
			continue
		}
		mode, ok := active[p.TemplatePath]
		if !ok {
			continue
		}
		for lane := 1; lane <= mode.ChildCount; lane++ {
			ports = append(ports, breakoutChild(p, mode, lane))
		}
	}
	m.PortTemplates = &ports
	return m, issues
}
func breakoutChild(p cm.CmdbPortTemplate, mode cm.CmdbBreakoutMode, lane int) cm.CmdbPortTemplate {
	p.Name = fmt.Sprintf("%s[%s:%d]", p.Name, mode.ModeName, lane)
	p.TemplatePath = fmt.Sprintf("%s%s%s/%d", p.TemplatePath, planningModePath, url.PathEscape(mode.ModeName), lane)
	p.SupportedSpeedBps = []int{mode.ChildSpeedBps}
	p.BreakoutModes = &[]cm.CmdbBreakoutMode{mode}
	return p
}
func modeParent(p cm.CmdbPortTemplate) (string, string) {
	if !strings.Contains(p.TemplatePath, planningModePath) {
		return p.Name, ""
	}
	path := strings.SplitN(p.TemplatePath, planningModePath, 2)
	mode := strings.SplitN(path[1], "/", 2)[0]
	decoded, _ := url.PathUnescape(mode)
	suffix := "[" + decoded + ":"
	i := strings.LastIndex(p.Name, suffix)
	if i < 0 {
		return p.Name, decoded
	}
	return p.Name[:i], decoded
}
func confirmedComputePatterns(in c.KickoffInteractiveInput) []string {
	reqs := networkRequirements(in.SiteConstraints)
	var selected []string
	for _, g := range in.DeviceGroups {
		if g.Quantity <= 0 || !usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
			continue
		}
		r := reqs[networkRequirementKey{value(g.NetworkGroup), "compute"}]
		pattern := string(value(r.ComputePattern))
		if r.ConfirmedDesign == nil || r.ConfirmedDesign.ArchitectureId != value(r.ComputeArchitectureId) || !isComputePattern(pattern) {
			return nil
		}
		if !slices.Contains(selected, pattern) {
			selected = append(selected, pattern)
		}
	}
	return selected
}

func ApplyNetworkIntent(in c.KickoffInteractiveInput, p c.KickoffEngineeringProposal) c.KickoffEngineeringProposal {
	requested := string(value(in.ComputePattern))
	oobRequested, storageRequested := skill.RequestedOOB(in), skill.RequestedStorage(in)
	patterns := []string{}
	for _, id := range p.PatternIds {
		if requested != "" && (id == "roce-rail-leaf-spine" || id == "ib-rail-leaf-spine" || id == "ethernet-dual-plane") {
			continue
		}
		if id == "oob-fanout" && !oobRequested {
			continue
		}
		if id == "storage-fanout" && !storageRequested {
			continue
		}
		patterns = append(patterns, id)
	}
	if requested != "" {
		patterns = append([]string{requested}, patterns...)
	} else if !slices.ContainsFunc(patterns, isComputePattern) {
		selected := append([]string{p.ReferenceId}, value(p.ReferenceIds)...)
		for _, ref := range skill.EngineeringCatalog().References {
			if !slices.Contains(selected, ref.ReferenceId) {
				continue
			}
			patternsByPreference := ref.PatternIds
			if ref.RecommendedComputePattern != nil {
				patternsByPreference = append([]string{*ref.RecommendedComputePattern}, ref.PatternIds...)
			}
			for _, id := range patternsByPreference {
				if !isComputePattern(id) {
					continue
				}
				if in.NetworkTechnology == "infiniband" && id != "ib-rail-leaf-spine" ||
					(in.NetworkTechnology == "roce" || in.NetworkTechnology == "ethernet") && id == "ib-rail-leaf-spine" {
					continue
				}
				if !slices.Contains(patterns, id) {
					patterns = append(patterns, id)
				}
				break
			}
		}
	}
	for _, flag := range []struct {
		id      string
		enabled bool
	}{{"oob-fanout", oobRequested}, {"storage-fanout", storageRequested}} {
		if !flag.enabled {
			continue
		}
		exists := false
		for _, id := range patterns {
			if id == flag.id {
				exists = true
			}
		}
		if !exists {
			patterns = append(patterns, flag.id)
		}
	}
	if HasComputeOverrides(in.SiteConstraints) {
		references := slices.Clone(value(p.ReferenceIds))
		remember := func(id string) {
			if id != "" && id != p.ReferenceId && !slices.Contains(references, id) {
				references = append(references, id)
			}
		}
		for _, requirement := range value(in.SiteConstraints.NetworkRequirements) {
			if requirement.Plane != c.KickoffRequirementCompute {
				continue
			}
			remember(value(requirement.ComputeReference))
			if pattern := string(value(requirement.ComputePattern)); pattern != "" && !slices.Contains(patterns, pattern) {
				patterns = append(patterns, pattern)
			}
		}
		p.ReferenceIds = &references
		for _, ref := range skill.EngineeringCatalog().References {
			if ref.ReferenceId != p.ReferenceId && !slices.Contains(references, ref.ReferenceId) {
				continue
			}
			recommended := value(ref.RecommendedComputePattern)
			if recommended == "" {
				if i := slices.IndexFunc(ref.PatternIds, isComputePattern); i >= 0 {
					recommended = ref.PatternIds[i]
				}
			}
			if recommended != "" && !slices.Contains(patterns, recommended) {
				patterns = append(patterns, recommended)
			}
		}
	}
	// 全部计算组确认后，旧草稿的全局模式和参考目录的首选模式不再追加计算架构。
	if confirmed := confirmedComputePatterns(in); len(confirmed) > 0 {
		patterns = slices.DeleteFunc(patterns, isComputePattern)
		patterns = append(confirmed, patterns...)
	}
	p.PatternIds = patterns
	p = skill.SetProposalPlanes(p, skill.HasManagementSwitch(in.DeviceGroups))
	if p.SwitchModels != nil {
		kept := (*p.SwitchModels)[:0:0]
		for _, model := range *p.SwitchModels {
			if slices.Contains(p.NetworkPlanes, string(model.NetworkPlane)) {
				kept = append(kept, model)
			}
		}
		p.SwitchModels = &kept
	}
	return p
}

func permittedCable(model cm.CmdbModelRevision, in c.KickoffInteractiveInput) bool {
	return allowsCableMedium(cableMedium(str(Ext(model), "cable_construction")), in)
}

func allowsCableMedium(medium string, in c.KickoffInteractiveInput) bool {
	if in.SiteConstraints == nil || len(value(in.SiteConstraints.AllowedCableMedia)) == 0 {
		return true
	}
	for _, allowed := range value(in.SiteConstraints.AllowedCableMedia) {
		if string(allowed) == medium {
			return true
		}
	}
	return false
}

// Cabling preferences apply after hardware, rate, media and route qualification.
func PreferSeparateOptics(in c.KickoffInteractiveInput) bool {
	method := value(in.CablingMethod)
	if method != "" && method != "recommend" {
		return method == "optical_transceiver" || method == "apc"
	}
	preferred := value(value(in.SiteConstraints).PreferredCabling)
	return (preferred == "" || preferred == "optical_transceiver") && allowsCableMedium("fiber", in)
}

func preferredCable(model cm.CmdbModelRevision, in c.KickoffInteractiveInput) bool {
	if in.SiteConstraints == nil {
		return false
	}
	construction := strings.ToLower(str(Ext(model), "cable_construction"))
	switch value(in.SiteConstraints.PreferredCabling) {
	case "aoc":
		return strings.Contains(construction, "aoc") || strings.Contains(construction, "active_optical") || strings.Contains(construction, "active optical") || strings.Contains(construction, "active-optical")
	case "dac":
		return cableMedium(construction) == "copper" && strings.Contains(construction, "dac")
	case "optical_transceiver":
		return cableMedium(construction) == "fiber" && !strings.Contains(construction, "aoc") && !strings.Contains(construction, "active")
	}
	return false
}

func methodAllows(m cm.CmdbModelRevision, in c.KickoffInteractiveInput) bool {
	if !permittedCable(m, in) {
		return false
	}
	method := string(value(in.CablingMethod))
	if method == "" || method == "recommend" {
		return true
	}
	construction := strings.ToLower(str(Ext(m), "cable_construction"))
	if method == "optical_transceiver" || method == "apc" {
		return false
	}
	if method == "dac" {
		return strings.Contains(construction, "dac") || strings.Contains(construction, "direct_attach") || strings.Contains(construction, "copper")
	}
	return strings.Contains(construction, "aoc") || strings.Contains(construction, "active_optical") ||
		strings.Contains(construction, "active optical") || strings.Contains(construction, "active-optical")
}

func isPlannedChannel(p cm.CmdbPortTemplate) bool {
	return strings.Contains(p.TemplatePath, planningModePath)
}
func portPlanningMetadata(p cm.CmdbPortTemplate) map[string]string {
	parent, mode := modeParent(p)
	fields := map[string]string{"network.template_path": strings.SplitN(p.TemplatePath, planningModePath, 2)[0]}
	if connector := value(p.Connector); connector != "" {
		fields["network.connector"] = connector
	}
	if mode != "" {
		fields["network.planning_channel_path"] = p.TemplatePath
		fields["network.planned_port_mode"] = mode
		fields["network.parent_port_name"] = parent
		fields["network.port_state"] = "expected_planning_channel"
	}
	return fields
}

// A 1:1 pattern reserves real remaining uplink capacity rather than assuming
// every cage has the same rate or mechanically dividing logical port count by two.
func downlinkCapacity(ports []cm.CmdbPortTemplate, rate int) int {
	if rate <= 0 {
		return 0
	}
	candidates := append([]cm.CmdbPortTemplate{}, ports...)
	sort.SliceStable(candidates, func(i, j int) bool { return speed(candidates[i]) < speed(candidates[j]) })
	var remaining int64
	for _, p := range candidates {
		remaining += int64(speed(p))
	}
	count := 0
	for _, p := range candidates {
		supported := false
		for _, s := range p.SupportedSpeedBps {
			if s == rate {
				supported = true
				break
			}
		}
		if !supported {
			continue
		}
		after := remaining - int64(speed(p))
		if after < int64(count+1)*int64(rate) {
			continue
		}
		remaining = after
		count++
	}
	return count
}
