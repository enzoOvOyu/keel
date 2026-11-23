package planning

import (
	"fmt"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"strings"
)

// 模板定义子资产和端口归属；只展开明确成员，不按NVL名称补数量/硬件身份。
func expandAssemblyDevices(ds []device, models map[uuid.UUID]cm.CmdbModelRevision) ([]device, []c.KickoffPlanningIssue) {
	out := []device{}
	issues := []c.KickoffPlanningIssue{}
	for _, d := range ds {
		out = append(out, d)
		if d.kind != "rack_scale_system" {
			continue
		}
		if len(value(d.model.AssemblyTemplates)) == 0 {
			issues = append(issues, issue("model", "ASSEMBLY_TEMPLATE_REQUIRED", d.group, "整柜配置缺少明确的子设备组成 / Rack-scale configuration has no member templates", 1))
			continue
		}
		for _, member := range value(d.model.AssemblyTemplates) {
			for n := 0; n < member.Quantity; n++ {
				m := cm.CmdbModelRevision{}
				if member.ModelRevisionId != nil {
					m = models[*member.ModelRevisionId]
				}
				ports := []cm.CmdbPortTemplate{}
				if member.PortTemplatePrefix != nil {
					prefix := *member.PortTemplatePrefix + "/"
					for _, p := range value(d.model.PortTemplates) {
						if strings.HasPrefix(p.TemplatePath, prefix) {
							p.TemplatePath = strings.TrimPrefix(p.TemplatePath, prefix)
							p.ComponentTemplateRef = nil
							ports = append(ports, p)
						}
					}
					m.PortTemplates = &ports
				}
				g := d.groupInput
				g.AssetType = string(member.AssetType)
				g.ModelRevisionId = member.ModelRevisionId
				g.ModelDescription = ""
				g.FixedUStart = nil
				g.FixedUPositions = nil
				g.SameRack = nil
				g.SeparateRacks = nil
				role := string(member.AssetType)
				if member.AssetType == "compute_tray" {
					role = "gpu_compute"
				} else if member.AssetType == "switch" {
					role = "assembly_management_switch"
					g.Purpose = "oob"
				}
				external := []string{}
				for _, purpose := range value(member.ExternalNetworkPurposes) {
					external = append(external, string(purpose))
				}
				if member.AssetType == "switch" && hasAssemblyPurpose(external, "oob") {
					role = "oob_switch"
				}
				child := device{externalPurposes: external, key: fmt.Sprintf("%s/%s-%03d", d.key, member.TemplatePath, n+1), group: d.group, kind: string(member.AssetType), role: role, model: m, groupInput: g, parent: d.key, assemblyPath: fmt.Sprintf("%s/%d", member.TemplatePath, n+1), face: string(value(member.MountingFace)), height: value(member.UHeight)}
				if child.face == "" {
					child.face = "both"
				}
				if member.UStart != nil && (n == 0 || member.UStep != nil) {
					child.start = *member.UStart + float32(n)*value(member.UStep)
				}
				out = append(out, child)
			}
		}
	}
	return out, issues
}

// 整柜使用一个规划机房位置，不能再当作服务器装进另一个机柜。
func reserveAssemblies(ds []device, rs []*rack, p c.KickoffPlanningPolicy) []c.KickoffPlanningIssue {
	issues := []c.KickoffPlanningIssue{}
	by := map[string]*device{}
	for i := range ds {
		d := &ds[i]
		by[d.key] = d
		if d.kind != "rack_scale_system" {
			continue
		}
		powerBlocked := false
		geometryBlocked := false
		for _, r := range rs {
			if d.rack != "" && d.rack != r.input.ResourceKey {
				continue
			}
			if r.assemblyReserved || r.input.RackCiId != nil || len(value(r.input.OccupiedU)) > 0 || len(value(r.input.ReservedU)) > 0 {
				continue
			}
			if !rackAllowed(d.groupInput, r.input) {
				continue
			}
			if r.room != nil && r.room.layout.Drawing != nil &&
				((r.widthM > 0 && value(d.model.Specification.WidthMm)/1000 > r.widthM+.01) ||
					(r.depthM > 0 && value(d.model.Specification.DepthMm)/1000 > r.depthM+.01)) {
				geometryBlocked = true
				continue
			}
			if !r.powerFits(*d, p) {
				powerBlocked = true
				continue
			}
			d.rack = r.input.ResourceKey
			d.parent = r.input.ResourceKey
			d.assemblyPath = "rack-scale-system"
			r.assemblyReserved = true
			r.assemblyModelID = ptr(d.model.ModelRevisionId)
			r.heightU = 0
			r.widthM = value(d.model.Specification.WidthMm) / 1000
			r.depthM = value(d.model.Specification.DepthMm) / 1000
			r.devices = 1
			r.addDevicePower(*d)
			// 原资源是待规划位置，不把通用空柜型号误绑定到交付整柜。
			r.input.ModelRevisionId = nil
			break
		}
		if d.rack == "" {
			if powerBlocked {
				msg := fmt.Sprintf("整柜需要 %s kW，可用位置的预留后容量或供电回路不足 / The rack-scale system needs %s kW; available positions lack post-reserve or feed capacity", demandKW(float64(value(d.power))), demandKW(float64(value(d.power))))
				issues = append(issues, issue("power", "ASSEMBLY_POWER_EXCEEDS_SITE", d.key, msg, 1))
			} else if geometryBlocked {
				i := issue("placement", "ASSEMBLY_FOOTPRINT_EXCEEDS_POSITION", d.key, "已登记的柜位占地小于整柜型号尺寸 / The declared position is smaller than the rack-scale model footprint", 1)
				i.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{d.group}), RackKeys: d.groupInput.ExcludedRacks, ModelRevisionId: d.groupInput.ModelRevisionId}
				issues = append(issues, i)
			} else {
				issues = append(issues, issue("placement", "ASSEMBLY_POSITION_REQUIRED", d.key, "需要可容纳整柜的独立规划位置 / Provide a dedicated planned position for the rack-scale system", 1))
			}
		}
	}
	for i := range ds {
		d := &ds[i]
		if d.kind != "rack_scale_system" && d.parent != "" {
			if parent := by[d.parent]; parent != nil {
				d.rack = parent.rack
				for _, r := range rs {
					if r.input.ResourceKey == d.rack {
						r.devices++
					}
				}
			}
		}
	}
	return issues
}

// 选交换机时使用同一成员模板需求，避免整柜端口漏算或把整柜所有备用口当需求。
func demandSlots(g c.KickoffInteractiveDeviceGroup, m cm.CmdbModelRevision, purpose string) []cm.CmdbPortTemplate {
	if g.AssetType != "rack_scale_system" {
		return endpointSlots(m, purpose, g.AssetType == "switch")
	}
	out := []cm.CmdbPortTemplate{}
	for _, member := range value(m.AssemblyTemplates) {
		if member.PortTemplatePrefix == nil || !templateAllowsPurpose(member, purpose) {
			continue
		}
		ports := []cm.CmdbPortTemplate{}
		prefix := *member.PortTemplatePrefix + "/"
		for _, p := range value(m.PortTemplates) {
			if strings.HasPrefix(p.TemplatePath, prefix) {
				p.TemplatePath = strings.TrimPrefix(p.TemplatePath, prefix)
				ports = append(ports, p)
			}
		}
		child := cm.CmdbModelRevision{PortTemplates: &ports}
		for n := 0; n < member.Quantity; n++ {
			out = append(out, Slots(child, purpose)...)
		}
	}
	return out
}

func demandRails(g c.KickoffInteractiveDeviceGroup, m cm.CmdbModelRevision) int {
	if g.AssetType != "rack_scale_system" {
		return len(Slots(m, "compute"))
	}
	n := 1
	for _, member := range value(m.AssemblyTemplates) {
		if member.AssetType != "compute_tray" || member.PortTemplatePrefix == nil || !templateAllowsPurpose(member, "compute") {
			continue
		}
		ps := []cm.CmdbPortTemplate{}
		prefix := *member.PortTemplatePrefix + "/"
		for _, p := range value(m.PortTemplates) {
			if strings.HasPrefix(p.TemplatePath, prefix) {
				p.TemplatePath = strings.TrimPrefix(p.TemplatePath, prefix)
				ps = append(ps, p)
			}
		}
		n = max(n, len(Slots(cm.CmdbModelRevision{PortTemplates: &ps}, "compute")))
	}
	return n
}

// 整柜取自己的型号几何；通用空柜尺寸不能渗入整柜坐标或线缆估算。
func refreshAssemblyGeometry(in c.KickoffInteractiveInput, rs []*rack, models map[uuid.UUID]cm.CmdbModelRevision) {
	anyAssembly := false
	in.Resources = append([]c.KickoffInteractiveRackResource{}, in.Resources...)
	for _, r := range rs {
		if r.assemblyModelID != nil {
			anyAssembly = true
			for i := range in.Resources {
				if in.Resources[i].ResourceKey == r.input.ResourceKey {
					in.Resources[i].ModelRevisionId = r.assemblyModelID
				}
			}
		}
	}
	if !anyAssembly {
		return
	}
	geometry, _ := roomGeometry(in, models)
	for _, r := range rs {
		if g, ok := geometry[r.input.ResourceKey]; ok {
			r.room = &g
		}
	}
}

func hasAssemblyPurpose(values []string, p string) bool {
	for _, v := range values {
		if v == p {
			return true
		}
	}
	return false
}
func templateAllowsPurpose(v cm.CmdbAssemblyTemplate, p string) bool {
	for _, x := range value(v.ExternalNetworkPurposes) {
		if string(x) == p {
			return true
		}
	}
	return false
}
