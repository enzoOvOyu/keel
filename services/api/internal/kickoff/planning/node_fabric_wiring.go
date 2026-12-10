package planning

import (
	"fmt"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Allocate explicit switch roles first. Only the unassigned inventory may be
// shared between tiers; unused inventory never supplies a fictitious port.
func hgxInventory(in c.KickoffInteractiveInput, group string, s c.KickoffHgxNcpSizing, models map[uuid.UUID]cm.CmdbModelRevision) ([]c.KickoffInteractiveDeviceGroup, []c.KickoffPlanningIssue) {
	var groups, stock []c.KickoffInteractiveDeviceGroup
	var findings []c.KickoffPlanningIssue
	for _, g := range in.DeviceGroups {
		if value(g.NetworkGroup) != group || g.Quantity <= 0 {
			continue
		}
		m := models[value(g.ModelRevisionId)]
		if !computeSwitchGroup(g) {
			groups = append(groups, g)
			if usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
				if _, err := nodeRailCages(m, s); err != nil {
					findings = append(findings, issue("model", "HGX_NCP_HOST_PORTS", g.GroupKey, err.Error(), g.Quantity))
				}
			}
			continue
		}
		if s.DocumentId == node400Document && m.ModelId.String() != "a0763012-020e-4787-b5e4-9807868f30f2" {
			continue
		}
		if !slices.Contains([]string{"539c94cc-356b-5a09-958c-0b7ad1ca719f", "a0763012-020e-4787-b5e4-9807868f30f2"}, m.ModelId.String()) && str(Ext(m), "manufacturer_part_number") != "920-9N42F-00RI-7C0" {
			continue
		}
		rate := s.LaneGbps * bitsPerGb
		modes := compatibleSwitchModes(m, map[int]bool{rate: true})
		g.PortModes = &modes
		expanded, errors := planningModel(g, m)
		if len(errors) == 0 && len(nodeSwitchChannels(expanded, rate)) == 51200/s.LaneGbps {
			stock = append(stock, g)
		}
	}
	for i, role := range []string{"leaf", "spine", "super_spine"} {
		need := []int{s.LeafCount, s.SpineCount, s.SuperSpineCount}[i]
		for _, flex := range []bool{false, true} {
			for k := range stock {
				g := stock[k]
				r := switchGroupRole(g)
				if need == 0 || g.Quantity == 0 || !(r == role && !flex || flex && (r == "" || r == "unassigned")) {
					continue
				}
				g.Quantity = min(need, g.Quantity)
				stock[k].Quantity -= g.Quantity
				need -= g.Quantity
				g.Role = ptr(role)
				if flex {
					g.GroupKey += "-" + role
				}
				groups = append(groups, g)
			}
		}
		if need > 0 {
			findings = append(findings, issue("network", "HGX_NCP_SWITCH_CAPACITY", role, fmt.Sprintf("%s 缺少 %d 台支持整机 %d×%dG 的计算交换机", role, need, 51200/s.LaneGbps, s.LaneGbps), need))
		}
	}
	return groups, findings
}

func nodeRailCages(m cm.CmdbModelRevision, s c.KickoffHgxNcpSizing) ([8]cm.CmdbPortTemplate, error) {
	var out [8]cm.CmdbPortTemplate
	for _, p := range value(m.PortTemplates) {
		if s.DocumentId == node400Document {
			for i := range out {
				if p.TemplatePath == fmt.Sprintf("cluster/QSFP112-%d", i+1) && strings.EqualFold(value(p.Connector), "QSFP112") && slices.Contains(p.SupportedSpeedBps, 400*bitsPerGb) {
					out[i] = p
				}
			}
			continue
		}
		for i := range out {
			if p.TemplatePath == fmt.Sprintf("cluster/OSFP%d", i+1) && strings.EqualFold(value(p.Connector), "OSFP") && slices.Contains(p.SupportedSpeedBps, 800*bitsPerGb) {
				out[i] = p
			}
		}
	}
	for i, p := range out {
		if s.DocumentId == node400Document {
			if p.TemplatePath == "" {
				return out, fmt.Errorf("Rail %d 缺少已发布的 400G QSFP112 端口", i+1)
			}
			continue
		}
		if p.TemplatePath == "" || !slices.ContainsFunc(value(p.BreakoutModes), func(m cm.CmdbBreakoutMode) bool {
			return m.ChildCount == s.Planes && m.ChildSpeedBps == s.LaneGbps*bitsPerGb && m.ModeName == fmt.Sprintf("%dx%dG", s.Planes, s.LaneGbps)
		}) {
			return out, fmt.Errorf("CX-8 Rail %d 缺少已发布的 %d×%dG OSFP 模式", i+1, s.Planes, s.LaneGbps)
		}
	}
	return out, nil
}

func nodeSwitchChannels(m cm.CmdbModelRevision, rate int) []cm.CmdbPortTemplate {
	return slices.DeleteFunc(switchSlots(m, "compute"), func(p cm.CmdbPortTemplate) bool {
		return !strings.Contains(p.TemplatePath, planningModePath) || !strings.EqualFold(value(p.Connector), "OSFP") || !slices.Contains(p.SupportedSpeedBps, rate)
	})
}

func ApplyNodeFabricGroups(in c.KickoffInteractiveInput, group string, choice c.KickoffComputeArchitectureChoice) c.KickoffInteractiveInput {
	in = setRubinDesignGroup(in, group, choice)
	for i := range in.DeviceGroups {
		g := &in.DeviceGroups[i]
		if value(g.NetworkGroup) == group && g.AssetType == "switch" {
			role := switchGroupRole(*g)
			if role != "" && role != "unassigned" {
				g.Role = &role
			}
		}
	}
	return in
}

func compileNodeFabrics(ds []device, plans map[string]c.KickoffHgxNcpSizing, schedule *scheduledCompute) error {
	for _, group := range slices.Sorted(maps.Keys(plans)) {
		if schedule.groups[group] {
			return fmt.Errorf("%s：项目端接表与已选 NCP 计算网重复指定", group)
		}
		links, err := nodeFabricPairs(ds, group, plans[group])
		if err != nil {
			return err
		}
		for _, l := range links {
			schedule.used[l.a+"/"+l.pa] = true
			schedule.used[l.b+"/"+l.pb] = true
		}
		schedule.links = append(schedule.links, links...)
		schedule.groups[group] = true
		schedule.upstream[group] = true
	}
	return nil
}

func nodeFabricPairs(ds []device, group string, s c.KickoffHgxNcpSizing) ([]pair, error) {
	var hosts, leaves, spines, cores []device
	ports := map[*[]cm.CmdbPortTemplate][]cm.CmdbPortTemplate{}
	rate := s.LaneGbps * bitsPerGb
	radix := 51200 / s.LaneGbps
	for _, d := range ds {
		if value(d.groupInput.NetworkGroup) != group {
			continue
		}
		if usesGPUFabric(d.kind, d.role) {
			hosts = append(hosts, d)
			continue
		}
		if d.kind != "switch" {
			continue
		}
		switch networkRole(d.role) {
		case "leaf":
			leaves = append(leaves, d)
		case "spine":
			spines = append(spines, d)
		case "super_spine":
			cores = append(cores, d)
		default:
			continue
		}
		key := d.model.PortTemplates
		if _, ok := ports[key]; !ok {
			ports[key] = nodeSwitchChannels(d.model, rate)
		}
		if len(ports[key]) != radix {
			return nil, fmt.Errorf("%s：缺少整机 %d×%dG 模式", d.key, radix, s.LaneGbps)
		}
	}
	if len(hosts) != s.Nodes || len(leaves) != s.LeafCount || len(spines) != s.SpineCount || len(cores) != s.SuperSpineCount {
		return nil, fmt.Errorf("%s：已确认的主机和各层交换机数量与生成输入不符", group)
	}
	for _, tier := range [][]device{hosts, leaves, spines, cores} {
		slices.SortFunc(tier, func(a, b device) int { return strings.Compare(a.key, b.key) })
	}
	single := s.DocumentId == node400Document
	var links []pair
	add := func(a, b device, pa, pb cm.CmdbPortTemplate, plane, rail, su int, shuffled bool) {
		socket := func(p cm.CmdbPortTemplate) string {
			parent, child, split := strings.Cut(p.TemplatePath, planningModePath)
			if !split {
				return parent + "/MPO-1"
			}
			_, n, _ := strings.Cut(child, "/")
			lane, _ := strconv.Atoi(n)
			return fmt.Sprintf("%s/MPO-%d", parent, 1+(lane-1)/(400/s.LaneGbps))
		}
		l := pair{nodeFabric: true, shuffle: shuffled, a: a.key, b: b.key, pa: pa.Name, pb: pb.Name, ap: pa, bp: pb, plane: "compute", technology: "ethernet", purpose: "roce", group: group, planningPlane: strconv.Itoa(plane + 1), linkRateBPS: rate, referenceOnly: true, refDirectSpan: !shuffled, refSocketA: socket(pa), refSocketB: socket(pb)}
		if single {
			l.referenceOnly = false
		}
		if rail >= 0 {
			l.rail = strconv.Itoa(rail + 1)
		}
		if su >= 0 {
			if s.Tiers == 3 {
				l.railGroup = su*s.NodesPerSu/512 + 1
			}
			reference := hgxNcpReference
			if single {
				l.railGroup = su/4 + 1
				reference = "hgx-" + string(value(hosts[0].groupInput.Platform)) + "-ra11859"
				if hosts[0].model.Specification.Infrastructure != nil {
					reference = "hgx-" + string(value(hosts[0].model.Specification.Infrastructure.ComputePlatform)) + "-ra11859"
				}
			}
			l.planningUnit = computeUnitKey(reference, su+1)
		}
		links = append(links, l)
	}
	leafLoad := make([]int, len(leaves))
	spineLoad := make([]int, len(spines))
	spineLinks := make([]int, len(spines))
	sw := func(d device, i int) cm.CmdbPortTemplate { return ports[d.model.PortTemplates][i] }
	for h, host := range hosts {
		cages, err := nodeRailCages(host.model, s)
		if err != nil {
			return nil, err
		}
		su := h / s.NodesPerSu
		mode := cm.CmdbBreakoutMode{ModeName: fmt.Sprintf("%dx%dG", s.Planes, s.LaneGbps), ChildCount: s.Planes, ChildSpeedBps: rate}
		for rail, cage := range cages {
			for plane := 0; plane < s.Planes; plane++ {
				i := (su*(8/s.RailsPerLeaf)+rail/s.RailsPerLeaf)*s.Planes + plane
				port := cage
				if !single {
					port = breakoutChild(cage, mode, plane+1)
				}
				slot := leafLoad[i]
				if s.AccessShuffle {
					// 两台相邻主机的同一 Rail 占同一个 Leaf MPO。每条 Rail
					// 单独对齐 MPO，末尾为奇数时保留另一半通道。
					nodesInSU := min(s.NodesPerSu, len(hosts)-su*s.NodesPerSu)
					slot = rail%s.RailsPerLeaf*((nodesInSU+1)/2*2) + h%s.NodesPerSu
				}
				add(host, leaves[i], port, sw(leaves[i], slot), plane, rail, su, s.AccessShuffle)
				leafLoad[i]++
			}
		}
	}
	// All peers within a plane form a full mesh. In three tiers a leaf
	// reaches only its rail group's SLG inside the 512-host block.
	offsets := make(map[[2]int]int)
	for i, leaf := range leaves {
		plane := i % s.Planes
		ordinal := i / s.Planes
		su := ordinal / (8 / s.RailsPerLeaf)
		peers, base := len(spines)/s.Planes, 0
		if s.Tiers == 3 {
			rails := 8 / s.RailsPerLeaf
			if single {
				// One spine for this rail pair in each populated SU of this pod.
				pod := su / 4
				peers = min(4, s.SuCount-pod*4)
				base = pod*16 + (ordinal%rails)*peers
			} else {
				peers = 32 / rails
				base = (su*s.NodesPerSu/512)*32 + (ordinal%rails)*peers
			}
		}
		key := [2]int{base, plane}
		// Keep the two 200G lanes of a direct MPO together. Rotate the
		// remainder so a partially populated SU does not overload the first spine.
		bundle := 1
		if !s.UplinkShuffle && s.LaneGbps == 200 {
			bundle = 2
		}
		for j := 0; j < leafLoad[i]; j++ {
			n := (base+(offsets[key]+j/bundle)%peers)*s.Planes + plane
			if bundle == 2 && j%bundle == 0 {
				// A partially used MPO must not share its remaining lane
				// with an uplink from a different Leaf.
				spineLoad[n] += spineLoad[n] % bundle
			}
			if spineLoad[n] >= radix || s.Tiers == 3 && spineLoad[n] >= radix/2 {
				return nil, fmt.Errorf("%s：Spine 下联超出端口预算", spines[n].key)
			}
			add(leaf, spines[n], sw(leaf, radix/2+j), sw(spines[n], spineLoad[n]), plane, -1, su, s.UplinkShuffle)
			spineLoad[n]++
			spineLinks[n]++
		}
		offsets[key] += (leafLoad[i] + bundle - 1) / bundle
	}
	if s.Tiers == 3 {
		coreLoad := make([]int, len(cores))
		columns := 32 / (8 / s.RailsPerLeaf)
		if single {
			columns = 4
		}
		width := len(cores) / s.Planes / columns
		for i, spine := range spines {
			plane := i % s.Planes
			col := i / s.Planes % columns
			if single {
				col = (i % 16) / min(4, s.SuCount-(i/16)*4)
			}
			for j := 0; j < spineLinks[i]; j++ {
				n := (col*width+j*width/spineLinks[i])*s.Planes + plane
				if single {
					n = col*width + (offsets[[2]int{-1, col}]+j)%width
				}
				if coreLoad[n] >= radix {
					return nil, fmt.Errorf("%s：SuperSpine 下联超出端口预算", cores[n].key)
				}
				add(spine, cores[n], sw(spine, radix/2+j), sw(cores[n], coreLoad[n]), plane, -1, -1, false)
				coreLoad[n]++
			}
			if single {
				offsets[[2]int{-1, col}] += spineLinks[i]
			}
		}
	}
	qualifyDirectSocketPairs(links)
	return links, nil
}
