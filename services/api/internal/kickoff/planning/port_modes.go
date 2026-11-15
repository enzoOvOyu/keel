package planning

import (
	"fmt"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"net/url"
	"sort"
	"strings"
)

const planningModePath = "/planning-mode/"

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
			child := p
			child.Name = fmt.Sprintf("%s[%s:%d]", p.Name, mode.ModeName, lane)
			child.TemplatePath = fmt.Sprintf("%s%s%s/%d", p.TemplatePath, planningModePath, url.PathEscape(mode.ModeName), lane)
			child.SupportedSpeedBps = []int{mode.ChildSpeedBps}
			child.BreakoutModes = &[]cm.CmdbBreakoutMode{mode}
			ports = append(ports, child)
		}
	}
	m.PortTemplates = &ports
	return m, issues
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
func ApplyNetworkIntent(in c.KickoffInteractiveInput, p c.KickoffEngineeringProposal) c.KickoffEngineeringProposal {
	requested := string(value(in.ComputePattern))
	if requested == "" && in.IncludeOob == nil && in.IncludeStorage == nil {
		return p
	}
	patterns := []string{}
	for _, id := range p.PatternIds {
		if requested != "" && (id == "roce-rail-leaf-spine" || id == "ib-rail-leaf-spine" || id == "ethernet-dual-plane") {
			continue
		}
		if id == "oob-fanout" && in.IncludeOob != nil && !*in.IncludeOob {
			continue
		}
		if id == "storage-fanout" && in.IncludeStorage != nil && !*in.IncludeStorage {
			continue
		}
		patterns = append(patterns, id)
	}
	if requested != "" {
		patterns = append([]string{requested}, patterns...)
	}
	for _, flag := range []struct {
		id      string
		enabled *bool
	}{{"oob-fanout", in.IncludeOob}, {"storage-fanout", in.IncludeStorage}} {
		if flag.enabled == nil || !*flag.enabled {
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
	planes := map[string]bool{}
	p.NetworkPlanes = []string{}
	for _, id := range patterns {
		plane := "compute"
		switch id {
		case "oob-fanout":
			plane = "oob"
		case "storage-fanout":
			plane = "storage"
		case "nvlink-internal":
			plane = "nvlink"
		}
		if !planes[plane] {
			p.NetworkPlanes = append(p.NetworkPlanes, plane)
			planes[plane] = true
		}
	}
	if p.SwitchModels != nil {
		kept := (*p.SwitchModels)[:0:0]
		for _, model := range *p.SwitchModels {
			if planes[string(model.NetworkPlane)] {
				kept = append(kept, model)
			}
		}
		p.SwitchModels = &kept
	}
	p.PatternIds = patterns
	return p
}

func methodAllows(m cm.CmdbModelRevision, in c.KickoffInteractiveInput) bool {
	method := string(value(in.CablingMethod))
	if method == "" || method == "recommend" {
		return true
	}
	construction := strings.ToLower(str(Ext(m), "cable_construction"))
	if method == "optical_transceiver" {
		return false
	}
	if method == "dac" {
		return strings.Contains(construction, "dac") || strings.Contains(construction, "direct_attach") || strings.Contains(construction, "copper")
	}
	return strings.Contains(construction, "aoc") || strings.Contains(construction, "active_optical")
}

func isPlannedChannel(p cm.CmdbPortTemplate) bool {
	return strings.Contains(p.TemplatePath, planningModePath)
}
func portPlanningMetadata(p cm.CmdbPortTemplate) map[string]string {
	parent, mode := modeParent(p)
	fields := map[string]string{"network.template_path": strings.SplitN(p.TemplatePath, planningModePath, 2)[0]}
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
