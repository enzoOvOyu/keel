package planning

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

type fabricDemandKey struct {
	group, path string
	revision    uuid.UUID
}
type fabricEnd struct {
	key  string
	port cm.CmdbPortTemplate
}
type fabricTail struct {
	end       fabricEnd
	partition string
}
type fabricWire struct {
	from, to      fabricEnd
	host          string
	ordinal, rate int
	partition     string
}
type fabricTrace struct {
	pending map[fabricCircuit][]fabricTail
	links   []fabricWire
}

// 从实际存储接入 Leaf 反向遍历；主机双口不能当作交换路径。
func (t fabricTrace) disconnectedHPS(demands []c.KickoffFabricPortDemand) int {
	clients := map[string]bool{}
	arrays := map[string]bool{}
	for _, d := range demands {
		key := d.GroupKey + "/" + d.PortPath
		if slices.Contains(value(d.Accesses), "hps") {
			clients[key] = true
		}
		if d.Service == "hps" {
			arrays[key] = true
		}
	}
	if len(clients) == 0 || len(arrays) == 0 {
		return 0
	}
	network := fabricCapacity{}
	destinations := map[string]int64{}
	for _, w := range t.links {
		if w.host == "" {
			network.connect(w.from.key, w.to.key, int64(w.rate))
		} else if arrays[w.host] {
			destinations[w.to.key] += int64(w.rate)
		}
	}
	seen := storageReachableSwitches(network, destinations)
	missing := 0
	for _, w := range t.links {
		if clients[w.host] && !seen[w.to.key] {
			missing++
		}
	}
	return missing
}

type ConfirmedFabric struct {
	group  string
	demand *c.KickoffProjectFabric
	wires  []fabricWire
}

// Reuse the preview's socket allocator on the original BOM. Binding by member
// revision and template path keeps optional services on the exact approved port.
func CompileConfirmedFabric(in c.KickoffInteractiveInput, group, url string, f *c.KickoffProjectFabric, models map[uuid.UUID]cm.CmdbModelRevision) (*ConfirmedFabric, error) {
	var doc *skill.FabricInterpretation
	for _, g := range in.DeviceGroups {
		if value(g.NetworkGroup) != group || !usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
			continue
		}
		doc = skill.ConfirmedFabricProgram(f.ReferenceId, url, f.SourceRevisionId, models[value(g.ModelRevisionId)])
		if doc != nil {
			break
		}
	}
	if doc == nil || doc.Rule.Page != f.Page {
		return nil, fmt.Errorf("%s：找不到已确认的融合网文档修订和规则页 %d", group, f.Page)
	}
	rows := make(map[fabricDemandKey]c.KickoffFabricPortDemand, len(f.Demands))
	for _, row := range f.Demands {
		rows[fabricDemandKey{row.GroupKey, row.PortPath, row.ModelRevisionId}] = row
	}
	trace := fabricTrace{pending: map[fabricCircuit][]fabricTail{}}
	replay := projectFabric(in, group, models, doc, nil, rows, &trace)
	label := group
	if label == "" {
		label = "默认网络组"
	}
	if replay == nil {
		return nil, fmt.Errorf("%s：当前设备未匹配已确认的融合网规则，请在网络连接要求中重新选用方案", label)
	}
	if replay.Status != "ready" && replay.Status != "additional_equipment" {
		return nil, fmt.Errorf("%s：%s", label, strings.Join(replay.Gaps, "；"))
	}
	empty := c.KickoffComputeArchitectureChoice{}
	if NetworkDesignDigest(empty, replay) != NetworkDesignDigest(empty, f) {
		for _, row := range replay.Demands {
			before, ok := rows[fabricDemandKey{row.GroupKey, row.PortPath, row.ModelRevisionId}]
			if ok && !slices.Equal(value(before.Accesses), value(row.Accesses)) {
				return nil, fmt.Errorf("%s · %s：融合网端口的逻辑服务已更新（%v → %v），请在网络连接要求中重新选用方案", row.GroupKey, row.PortPath, value(before.Accesses), value(row.Accesses))
			}
		}
		return nil, fmt.Errorf("%s：当前融合网端口分配与已确认方案不一致，请在网络连接要求中重新选用方案", label)
	}
	return &ConfirmedFabric{group, replay, trace.links}, nil
}

func (f *ConfirmedFabric) size(in *c.KickoffInteractiveInput) []c.KickoffPlanningIssue {
	var issues []c.KickoffPlanningIssue
	counts := map[string]int{}
	for _, pool := range f.demand.Pools {
		counts[pool.GroupKey] += pool.Switches
	}
	// Extra chassis proposed and confirmed on the recommendation page must exist
	// as planning targets before any socket can be assigned to them.
	for i := range in.DeviceGroups {
		g := &in.DeviceGroups[i]
		if value(g.NetworkGroup) != f.group || g.AssetType != "switch" {
			continue
		}
		needed := counts[g.GroupKey]
		if needed < g.Quantity && switchGroupRole(*g) == ManagementSwitchRole && g.FixedRack == nil && g.FixedRow == nil && g.FixedUStart == nil && g.FixedUPositions == nil {
			// Keep independently declared external handoffs, including stable device ordinals.
			for _, link := range value(value(in.SiteConstraints).ExternalLinks) {
				for _, key := range []string{link.Local.Device, value(link.Remote).Device} {
					if suffix, ok := strings.CutPrefix(key, g.GroupKey+"-"); ok {
						if ordinal, err := strconv.Atoi(suffix); err == nil && ordinal <= g.Quantity {
							needed = max(needed, ordinal)
						}
					}
				}
			}
			if spare := g.Quantity - needed; spare > 0 {
				item := issue("network", "MANAGEMENT_SWITCH_SPARES", g.GroupKey, fmt.Sprintf("已确认的融合网部署 %d 台，剩余 %d 台列为规划备件", needed, spare), spare)
				item.Severity = "info"
				item.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &f.group, Plane: ptr("management"), ModelRevisionId: g.ModelRevisionId, Required: ptr(needed), Available: ptr(g.Quantity)}
				issues = append(issues, item)
				g.Quantity = needed
			}
		}
		g.Quantity = max(needed, g.Quantity)
	}
	return issues
}

func (f *ConfirmedFabric) wire(ds []device, s *scheduledCompute) error {
	hosts := map[string][]fabricEnd{}
	wanted := map[fabricDemandKey]bool{}
	services := map[string]string{}
	accesses := map[string][]c.KickoffConvergedService{}
	for _, d := range f.demand.Demands {
		wanted[fabricDemandKey{d.GroupKey, d.PortPath, d.ModelRevisionId}] = true
		services[d.GroupKey+"/"+d.PortPath] = d.Service
		accesses[d.GroupKey+"/"+d.PortPath] = value(d.Accesses)
	}
	devices := map[string]bool{}
	for _, d := range ds {
		if value(d.groupInput.NetworkGroup) != f.group {
			continue
		}
		devices[d.key] = true
		if d.kind == "rack_scale_system" {
			continue
		}
		prefix := ""
		if d.parent != "" {
			pos := strings.LastIndexByte(d.assemblyPath, '/')
			if pos < 0 {
				continue
			}
			prefix = d.assemblyPath[:pos+1]
		}
		for _, p := range value(d.model.PortTemplates) {
			path := prefix + p.TemplatePath
			if wanted[fabricDemandKey{d.group, path, d.model.ModelRevisionId}] {
				key := d.group + "/" + path
				hosts[key] = append(hosts[key], fabricEnd{d.key, p})
			}
		}
	}
	for _, ends := range hosts {
		slices.SortFunc(ends, func(a, b fabricEnd) int { return strings.Compare(a.key, b.key) })
	}
	for _, w := range f.wires {
		a, b := w.from, w.to
		if w.host != "" {
			if w.ordinal >= len(hosts[w.host]) {
				return fmt.Errorf("%s：已确认端口 %s 第 %d 个设备实例未展开", f.group, w.host, w.ordinal+1)
			}
			a = hosts[w.host][w.ordinal]
		}
		if !devices[a.key] || !devices[b.key] {
			return fmt.Errorf("%s：已确认交换机 %s 或 %s 未展开放置", f.group, a.key, b.key)
		}
		for _, end := range []fabricEnd{a, b} {
			key := end.key + "/" + end.port.Name
			if s.used[key] {
				return fmt.Errorf("%s：已确认端口 %s 被两条线路占用", f.group, key)
			}
			s.used[key] = true
		}
		plane := "management"
		if w.partition == "hps" {
			plane = "storage"
		}
		s.links = append(s.links, pair{a: a.key, b: b.key, pa: a.port.Name, pb: b.port.Name, ap: a.port, bp: b.port, linkRateBPS: w.rate, group: f.group, plane: plane, planningPlane: w.partition, service: services[w.host], accesses: accesses[w.host], technology: "ethernet"})
	}
	if s.converged == nil {
		s.converged = map[string]bool{}
	}
	s.converged[f.group] = true
	return nil
}

func SizeConfirmedFabrics(in c.KickoffInteractiveInput, fabrics map[string]*ConfirmedFabric) (c.KickoffInteractiveInput, []c.KickoffPlanningIssue) {
	var issues []c.KickoffPlanningIssue
	if len(fabrics) > 0 {
		in.DeviceGroups = slices.Clone(in.DeviceGroups)
		for _, group := range slices.Sorted(maps.Keys(fabrics)) {
			issues = append(issues, fabrics[group].size(&in)...)
		}
	}
	return in, issues
}

func appendConfirmedWiring(ds []device, fabrics map[string]*ConfirmedFabric, s *scheduledCompute) error {
	for _, group := range slices.Sorted(maps.Keys(fabrics)) {
		if err := fabrics[group].wire(ds, s); err != nil {
			return err
		}
	}
	return nil
}
