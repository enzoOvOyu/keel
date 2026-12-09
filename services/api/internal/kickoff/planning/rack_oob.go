package planning

import (
	"path"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

type rackOOBAccess struct {
	device device
	ports  []cm.CmdbPortTemplate
	used   int
}

func rackOOBSwitch(d device) bool {
	return d.parent != "" && d.kind == "switch" && networkRole(d.role) == "oob_switch"
}

// 已发布装配模板的列端 BMC 接项目带外接入交换机。
func rowOOBShelf(d device) bool {
	return (d.assemblyWiring != nil || hasAssemblyPurpose(d.externalPurposes, "oob")) &&
		slices.ContainsFunc(value(d.model.PortTemplates), func(p cm.CmdbPortTemplate) bool {
			return rowAccessPort(d.assemblyWiring, d.assemblyPath, p.TemplatePath)
		})
}

func rowAccessPort(wiring *skill.AssemblyWiring, member, port string) bool {
	if wiring == nil {
		return port == "oob/row-bmc"
	}
	rule := wiring.MemberRule(member, port)
	return rule != nil && rule.Peer == "@row"
}

func rackOOBAccessByAssembly(ds []device) map[string][]rackOOBAccess {
	out := map[string][]rackOOBAccess{}
	for _, d := range ds {
		if rackOOBSwitch(d) {
			out[d.parent] = append(out[d.parent], rackOOBAccess{device: d, ports: switchSlots(d.model, "oob")})
		}
	}
	return out
}

// The NCP rack template assigns fixed management responsibilities to its two
// ToRs. Apply the assignment by member and port template paths within that rack.
const ncpBF4ToR = "oob/bf4-tor/1"
const ncpHostToR = "oob/host-tor/1"

func rackOOBTarget(d device, port cm.CmdbPortTemplate, peers []rackOOBAccess) string {
	if d.assemblyWiring != nil {
		if rule := d.assemblyWiring.MemberRule(d.assemblyPath, port.TemplatePath); rule != nil {
			return rule.Peer
		}
		return ""
	}
	hasNCPToR := false
	for _, peer := range peers {
		if peer.device.assemblyPath == ncpBF4ToR || peer.device.assemblyPath == ncpHostToR {
			hasNCPToR = true
			break
		}
	}
	if !hasNCPToR {
		return ""
	}
	switch {
	case d.kind == "compute_tray" && port.TemplatePath == "oob/bf4-bmc":
		return ncpBF4ToR
	case d.kind == "compute_tray" && port.TemplatePath == "oob/host-bmc", d.kind == "switch_tray":
		return ncpHostToR
	default:
		return ""
	}
}

// 柜内端接按整柜实例隔离。柜外汇聚继续使用独立上联预算。
func connectRackOOB(ds []device, access map[string][]rackOOBAccess, used map[string]bool) ([]pair, []c.KickoffPlanningIssue) {
	var links []pair
	var issues []c.KickoffPlanningIssue
	for _, d := range ds {
		peers := access[d.parent]
		if len(peers) == 0 || rackOOBSwitch(d) || (d.assemblyWiring == nil && rowOOBShelf(d)) {
			continue
		}
		ports := deviceEndpointSlots(d, "oob")
		ports = append(ports, Slots(d.model, "shared_management_ipmi")...)
		report := func(code, subject, message string) {
			i := issue("network", code, subject, message, 1)
			i.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{d.group}), NetworkGroup: d.groupInput.NetworkGroup, Plane: ptr("oob")}
			issues = append(issues, i)
		}
		if len(ports) == 0 && (d.kind == "compute_tray" || d.kind == "switch_tray" || d.kind == "power_shelf") {
			report("OOB_MANAGEMENT_PORT_UNKNOWN", d.key, "整柜成员缺带外管理口模板 / Rack member has no OOB port template")
		}
		for _, port := range ports {
			if d.assemblyWiring != nil {
				rule := d.assemblyWiring.MemberRule(d.assemblyPath, port.TemplatePath)
				if rule == nil || strings.HasPrefix(rule.Peer, "@") {
					continue
				}
			}
			end := d.key + "/" + port.Name
			if value(port.Connector) == "" || speed(port) == 0 {
				report("ENDPOINT_SPEED_UNKNOWN", end, "柜内带外口缺接头或速率，端接待补 / Rack OOB port has no connector or speed")
				detail := issues[len(issues)-1].Detail
				if d.model.ModelRevisionId != uuid.Nil {
					detail.ModelRevisionId = &d.model.ModelRevisionId
				}
				if d.rack != "" {
					detail.RackKeys = ptr([]string{d.rack})
				}
				continue
			}
			var selected *rackOOBAccess
			var target cm.CmdbPortTemplate
			targetPath := rackOOBTarget(d, port, peers)
			if !used[end] && isCopperAccess(port) && networkPort(port, "ethernet") {
				for i := range peers {
					peer := &peers[i]
					if targetPath != "" && peer.device.assemblyPath != targetPath && path.Dir(peer.device.assemblyPath) != targetPath {
						continue
					}
					if selected != nil && selected.used <= peer.used {
						continue
					}
					for _, candidate := range peer.ports {
						if rule := d.assemblyWiring.MemberRule(d.assemblyPath, port.TemplatePath); rule != nil && (!slices.Contains(candidate.SupportedSpeedBps, int(rule.Rate)) || !slices.Contains(port.SupportedSpeedBps, int(rule.Rate))) {
							continue
						}
						if !used[peer.device.key+"/"+candidate.Name] && networkPort(candidate, "ethernet") && compatible(port, candidate) {
							selected, target = peer, candidate
							break
						}
					}
				}
			}
			if selected == nil {
				report("ENDPOINT_CAPACITY_GAP", end, "同柜带外交换机缺可用兼容接入口 / No compatible access port on this rack's OOB switches")
				continue
			}
			selected.used++
			used[end], used[selected.device.key+"/"+target.Name] = true, true
			rate := 0
			if rule := d.assemblyWiring.MemberRule(d.assemblyPath, port.TemplatePath); rule != nil {
				rate = int(rule.Rate)
			}
			links = append(links, pair{linkRateBPS: rate, a: d.key, b: selected.device.key, pa: port.Name, pb: target.Name,
				ap: port, bp: target, plane: "oob", technology: "ethernet", group: value(d.groupInput.NetworkGroup)})
		}
	}
	return links, issues
}
