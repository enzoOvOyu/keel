package planning

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// Catalog coordinates take precedence. A different OEM layout must never be
// partially overlaid with the sample rack from the confirmed reference.
func compatibleAssemblyElevation(m cm.CmdbModelRevision, example *skill.AssemblyElevationExample) bool {
	if infra := m.Specification.Infrastructure; infra != nil && infra.RackHeightU != nil && *infra.RackHeightU != example.RackU {
		return false
	}
	for _, a := range value(m.AssemblyTemplates) {
		group, ok := example.Members[a.TemplatePath]
		if !ok || len(group.Starts) != a.Quantity || (a.UHeight != nil && *a.UHeight != float32(group.Height)) {
			return false
		}
		for i, start := range group.Starts {
			if v := value(a.UPositions); i < len(v) {
				if v[i] != float32(start) {
					return false
				}
			} else if a.UStart != nil && (i == 0 || a.UStep != nil) && *a.UStart+float32(i)*value(a.UStep) != float32(start) {
				return false
			}
		}
	}
	return true
}

// 模板定义子资产和端口归属；只展开明确成员，不按名称补数量。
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
		wiring := skill.CatalogAssemblyWiring(d.model)
		for _, member := range value(d.model.AssemblyTemplates) {
			model := assemblyMemberModel(d.model, member, models)
			if member.AssetType == "compute_tray" {
				model = applyRubinTrayMode(model)
			}
			for n := 0; n < member.Quantity; n++ {
				m := model
				g := d.groupInput
				g.AssetType = string(member.AssetType)
				g.ModelRevisionId = member.ModelRevisionId
				g.ModelDescription = ""
				g.StorageBondPorts = memberStorageBondPorts(d.groupInput, member)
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
				child := device{assemblyWiring: wiring, referenceModelID: d.model.ModelId, externalPurposes: external, key: fmt.Sprintf("%s/%s-%03d", d.key, member.TemplatePath, n+1), group: d.group, kind: string(member.AssetType), role: role, model: m, groupInput: g, parent: d.key, assemblyPath: fmt.Sprintf("%s/%d", member.TemplatePath, n+1), face: string(value(member.MountingFace)), height: value(member.UHeight)}
				if member.PortTemplatePrefix != nil {
					child.moduleParent = &d.model
					child.modulePortPrefix = *member.PortTemplatePrefix + "/"
				}
				if child.face == "" {
					child.face = "both"
				}
				if positions := value(member.UPositions); n < len(positions) {
					child.start = positions[n]
				} else if member.UStart != nil && (n == 0 || member.UStep != nil) {
					child.start = *member.UStart + float32(n)*value(member.UStep)
				}
				if example := d.assemblyElevation; example != nil && (child.start == 0 || child.height == 0) {
					group := example.Members[member.TemplatePath]
					child.start, child.height = float32(group.Starts[n]), float32(group.Height)
					child.elevationBasis = fmt.Sprintf("reference_sample_p%d", example.Page)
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
	var systems []*device
	dedicated := map[string]bool{}
	rackByKey := map[string]*rack{}
	for _, r := range rs {
		rackByKey[r.input.ResourceKey] = r
	}
	for i := range ds {
		d := &ds[i]
		by[d.key] = d
		if d.kind == "rack_scale_system" {
			systems = append(systems, d)
		} else if d.parent == "" && value(d.groupInput.FixedRack) != "" {
			dedicated[*d.groupInput.FixedRack] = true
		}
	}
	slices.SortStableFunc(systems, func(a, b *device) int {
		rank := func(d *device) int {
			if d.rack != "" || value(d.groupInput.FixedRack) != "" {
				return 0
			}
			if value(d.groupInput.FixedRow) != "" {
				return 1
			}
			return 2
		}
		return rank(a) - rank(b)
	})
	for _, d := range systems {
		powerBlocked := false
		geometryBlocked := false
		for _, r := range rs {
			if d.rack != "" && d.rack != r.input.ResourceKey {
				continue
			}
			if dedicated[r.input.ResourceKey] || r.assemblyReserved || r.input.RackCiId != nil || len(value(r.input.OccupiedU)) > 0 || len(value(r.input.ReservedU)) > 0 {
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
			if infra := d.model.Specification.Infrastructure; infra != nil {
				r.heightU = float32(value(infra.RackHeightU))
			}
			if r.heightU == 0 && d.assemblyElevation != nil {
				r.heightU = float32(d.assemblyElevation.RackU)
				r.elevationBasis = fmt.Sprintf("reference_sample_p%d", d.assemblyElevation.Page)
			}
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
				if r := rackByKey[d.rack]; r != nil {
					r.devices++
				}
			}
		}
	}
	return issues
}

// The published member model supplies the exact capabilities when the rack
// revision does not publish its own external port overlay for that member.
func assemblyMemberModel(parent cm.CmdbModelRevision, member cm.CmdbAssemblyTemplate, models map[uuid.UUID]cm.CmdbModelRevision) cm.CmdbModelRevision {
	model := models[value(member.ModelRevisionId)]
	if member.PortTemplatePrefix == nil {
		return model
	}
	var ports []cm.CmdbPortTemplate
	prefix := *member.PortTemplatePrefix + "/"
	for _, port := range value(parent.PortTemplates) {
		if strings.HasPrefix(port.TemplatePath, prefix) {
			port.TemplatePath = strings.TrimPrefix(port.TemplatePath, prefix)
			port.ComponentTemplateRef = nil
			ports = append(ports, port)
		}
	}
	if len(ports) > 0 {
		// The assembly overlay pins this member's uplinks. Its published
		// switch revision still owns the rack-local copper access ports.
		if member.AssetType == "switch" && templateAllowsPurpose(member, "oob") {
			for _, access := range switchSlots(model, "oob") {
				if !slices.ContainsFunc(ports, func(p cm.CmdbPortTemplate) bool {
					return p.Name == access.Name || p.TemplatePath == access.TemplatePath
				}) {
					ports = append(ports, access)
				}
			}
		}
		model.PortTemplates = &ports
	}
	return model
}

func memberStorageBondPorts(g c.KickoffInteractiveDeviceGroup, member cm.CmdbAssemblyTemplate) *[]string {
	if g.StorageBondPorts == nil || member.AssetType != "compute_tray" {
		return nil
	}
	if member.PortTemplatePrefix == nil {
		return g.StorageBondPorts
	}
	prefix := *member.PortTemplatePrefix + "/"
	var paths []string
	for _, path := range *g.StorageBondPorts {
		if local, found := strings.CutPrefix(path, prefix); found {
			paths = append(paths, local)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return &paths
}

// 整柜容量估算与端接展开使用同一个成员型号及外联端口定义。
func demandSlots(g c.KickoffInteractiveDeviceGroup, m cm.CmdbModelRevision, models map[uuid.UUID]cm.CmdbModelRevision, purpose string) []cm.CmdbPortTemplate {
	externalSlots := func(model cm.CmdbModelRevision, isSwitch bool) []cm.CmdbPortTemplate {
		ports := endpointSlots(model, purpose, isSwitch)
		if purpose == "oob" {
			ports = append(ports, endpointSlots(model, "shared_management_ipmi", isSwitch)...)
		}
		return ports
	}
	if g.AssetType != "rack_scale_system" {
		ports := externalSlots(m, g.AssetType == "switch")
		if purpose == "storage" && storagePlanningTarget(g.AssetType) {
			ports = filteredStorageSlots(ports, value(g.StorageBondPorts))
		}
		return ports
	}
	rackHasManagement := purpose == "oob" && slices.ContainsFunc(value(m.AssemblyTemplates), func(member cm.CmdbAssemblyTemplate) bool {
		return member.AssetType == "switch" && templateAllowsPurpose(member, "oob")
	})
	wiring := skill.CatalogAssemblyWiring(m)
	var out []cm.CmdbPortTemplate
	for _, member := range value(m.AssemblyTemplates) {
		if (!templateAllowsPurpose(member, purpose) && !(purpose == "management" && member.AssetType == "compute_tray")) || purpose == "oob" && member.AssetType == "switch" {
			continue
		}
		ports := externalSlots(assemblyMemberModel(m, member, models), member.AssetType == "switch")
		if rackHasManagement {
			ports = slices.DeleteFunc(ports, func(port cm.CmdbPortTemplate) bool {
				return !rowAccessPort(wiring, member.TemplatePath+"/1", port.TemplatePath)
			})
		}
		if purpose == "storage" {
			ports = filteredStorageSlots(ports, value(memberStorageBondPorts(g, member)))
		}
		for n := 0; n < member.Quantity; n++ {
			out = append(out, ports...)
		}
	}
	return out
}

func demandRails(g c.KickoffInteractiveDeviceGroup, m cm.CmdbModelRevision, models map[uuid.UUID]cm.CmdbModelRevision) int {
	if g.AssetType != "rack_scale_system" {
		return len(Slots(m, "compute"))
	}
	n := 1
	for _, member := range value(m.AssemblyTemplates) {
		if member.AssetType == "compute_tray" && templateAllowsPurpose(member, "compute") {
			n = max(n, len(Slots(assemblyMemberModel(m, member, models), "compute")))
		}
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
					// 保留项目已明确的柜位包络用于走线。OEM 外形未知时不以空值重排整座机房。
					if r.room != nil && value(r.room.drawing.WidthM) > 0 && value(r.room.drawing.DepthM) > 0 &&
						(r.widthM <= 0 || r.depthM <= 0) && r.widthM <= *r.room.drawing.WidthM && r.depthM <= *r.room.drawing.DepthM {
						r.slotEnvelope = true
					} else {
						in.Resources[i].ModelRevisionId = r.assemblyModelID
					}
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
			if r.slotEnvelope {
				g.drawing.ModelRevisionId = r.assemblyModelID
				if r.heightU > 0 {
					g.drawing.HeightU = ptr(int(r.heightU))
				} else {
					g.drawing.HeightU = nil
				}
			}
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
