package planning

import (
	"slices"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// The template path identifies a selected host adapter port. The concrete
// connection supplies the local and remote identities at commit time.
func storageBondMember(d device, port cm.CmdbPortTemplate, mode, plane, technology string) int {
	selected := value(d.groupInput.StorageBondPorts)
	if technology != "ethernet" || len(selected) < 2 || !storagePlanningTarget(d.kind) ||
		!slices.Contains(selected, port.TemplatePath) {
		return 0
	}
	if plane == "storage" && mode != "none" && mode != "converged" ||
		plane == "management" && mode == "converged" && storageAccessSlot(port) {
		return len(selected)
	}
	return 0
}

func checkStorageBonds(ds []device, modes map[string]string, pairs []pair) []c.KickoffPlanningIssue {
	devices := make(map[string]device)
	for _, d := range ds {
		if len(value(d.groupInput.StorageBondPorts)) > 1 && storagePlanningTarget(d.kind) &&
			modes[value(d.groupInput.NetworkGroup)] != "none" {
			devices[d.key] = d
		}
	}
	if len(devices) == 0 {
		return nil
	}
	wired := make(map[string]map[string]bool, len(devices))
	for _, link := range pairs {
		for _, end := range []struct {
			key  string
			port cm.CmdbPortTemplate
		}{{link.a, link.ap}, {link.b, link.bp}} {
			if d, ok := devices[end.key]; ok && storageBondMember(d, end.port, modes[link.group], link.plane, link.technology) > 0 {
				if wired[d.key] == nil {
					wired[d.key] = map[string]bool{}
				}
				wired[d.key][end.port.TemplatePath] = true
			}
		}
	}
	var issues []c.KickoffPlanningIssue
	for _, d := range ds {
		if _, ok := devices[d.key]; !ok {
			continue
		}
		ports := value(d.groupInput.StorageBondPorts)
		missing := slices.DeleteFunc(slices.Clone(ports), func(path string) bool { return wired[d.key][path] })
		if len(missing) == 0 {
			continue
		}
		i := issue("network", "STORAGE_BOND_MEMBER_UNKNOWN", d.key,
			"计划 Bond 缺少端接 / Planned Bond members without a peer: "+strings.Join(missing, ", "), len(missing))
		i.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{d.group}), ModelRevisionId: d.groupInput.ModelRevisionId, Required: ptr(len(ports)), Available: ptr(len(wired[d.key]))}
		issues = append(issues, i)
	}
	return issues
}
