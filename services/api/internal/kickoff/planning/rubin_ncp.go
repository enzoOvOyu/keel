package planning

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

const (
	rubinNCPReference = "vera-rubin-nvl72-ncp"
	rubinRacksPerSU   = 14
)

type rubinNCPImplementation struct {
	name          string
	partNumber    string
	planeSharing  int
	accessShuffle bool
}

var rubinNCPImplementations = []rubinNCPImplementation{
	{"SN6600-LD", "920-9N62F-00LI-GC1", 1, true},
	{"SN6810-LD", "920-9N64K-00LI-GC0", 1, true},
	{"SN6800-LD", "920-9N67K-00LA-GC0", 4, false},
}

// NCP #1151654, slides 23 and 29–37. Each single-ASIC leaf has
// a 512-lane radix. The multi-ASIC design groups four logical planes
// per chassis and budgets the same radix independently for each ASIC.
func rubinNCPSizing(racks int, variant rubinNCPImplementation, uplinks int) c.KickoffComputeReferenceSizing {
	const planes, rails, lanesPerASIC = 8, 4, 512
	units := (racks + rubinRacksPerSU - 1) / rubinRacksPerSU
	logicalLeaves := units * rails
	perPlaneSpines := 1
	for uplinks%perPlaneSpines != 0 || logicalLeaves*(uplinks/perPlaneSpines) > lanesPerASIC {
		perPlaneSpines++
	}
	physicalGroups := planes / variant.planeSharing
	pages := []int{23, 29, 30, 32, 34, 35}
	switch {
	case variant.planeSharing == 4:
		pages = []int{23, 29, 31, 37}
	case uplinks == 256:
		pages = []int{23, 30, 32, 36}
	}
	return c.KickoffComputeReferenceSizing{
		DocumentId: "1151654", DocumentRevision: "2026-08-12", SourcePages: pages,
		Implementation: variant.name, Racks: racks, RacksPerSu: rubinRacksPerSU, UnitCount: units,
		Planes: planes, Rails: rails, LeafCount: logicalLeaves * physicalGroups,
		SpineCount: perPlaneSpines * physicalGroups, AccessLaneGbps: 200,
		AccessShuffle: variant.accessShuffle, UplinkShuffle: variant.accessShuffle && units >= 33,
		UplinksPerLeaf: uplinks,
	}
}

func rubinNCPArchitectureOptions(in c.KickoffInteractiveInput, group string, racks int, matrix []c.KickoffComputeArchitectureChoice, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffComputeArchitectureChoice {
	refIndex := slices.IndexFunc(matrix, func(choice c.KickoffComputeArchitectureChoice) bool {
		return choice.Reference.ReferenceId == rubinNCPReference
	})
	// The octal-plane plan starts at one documented 14-rack block. Smaller
	// deployments use the separately matched dual-plane reference.
	if refIndex < 0 || racks < rubinRacksPerSU || racks > rubinRacksPerSU*128 {
		return matrix
	}
	base := matrix[refIndex]
	base.PatternId = "roce-rail-leaf-spine"
	var links scheduledCompute
	var devices map[string]device
	var routes map[[4]string]c.KickoffOpticalShuffleRoute
	var scheduleErr error
	if scheduledComputeGroups(in)[group] {
		// The explicit circuit importer carries the actual OEM/channel mapping.
		// Reuse the same resolver as generation, including rate and port occupancy.
		ds, _ := planningDevices(in, models, Policy(in))
		links, scheduleErr = scheduleOpticalCompute(ds, in.SiteConstraints)
		devices = make(map[string]device, len(ds))
		for _, d := range ds {
			devices[d.key] = d
		}
		routes = make(map[[4]string]c.KickoffOpticalShuffleRoute)
		if scheduleErr == nil {
			inScope := slices.DeleteFunc(slices.Clone(value(in.SiteConstraints.OpticalShuffleRoutes)), func(r c.KickoffOpticalShuffleRoute) bool {
				return r.PlannedCompute == nil || value(devices[r.SourceDevice].groupInput.NetworkGroup) != group
			})
			for _, r := range inScope {
				routes[[4]string{r.SourceDevice, r.SourcePort, r.DestinationDevice, r.DestinationPort}] = r
			}
			site := *in.SiteConstraints
			site.OpticalShuffleRoutes = &inScope
			scopedLinks := slices.DeleteFunc(slices.Clone(links.links), func(p pair) bool { return p.group != group })
			in.SiteConstraints = &site
			_, scheduleErr = routeOpticalShuffle(in, ds, scopedLinks, makeCableIndex(slices.Collect(maps.Values(models)), nil))
		}
	}
	var options []c.KickoffComputeArchitectureChoice
	for _, variant := range rubinNCPImplementations {
		var leaves, spines, flexible int
		for _, device := range in.DeviceGroups {
			if value(device.NetworkGroup) != group || !computeSwitchGroup(device) ||
				!strings.EqualFold(str(Ext(models[value(device.ModelRevisionId)]), "manufacturer_part_number"), variant.partNumber) {
				continue
			}
			switch switchGroupRole(device) {
			case "leaf":
				leaves += device.Quantity
			case "spine":
				spines += device.Quantity
			case "", "unassigned":
				flexible += device.Quantity
			}
		}
		budgets := []int{252}
		if racks == 16*rubinRacksPerSU && variant.accessShuffle {
			budgets = append(budgets, 256)
		}
		for _, uplinks := range budgets {
			sizing := rubinNCPSizing(racks, variant, uplinks)
			sizing.StockedSwitches = leaves + spines + flexible
			choice := base
			choice.Reference.ScalableUnitSize = sizing.RacksPerSu
			choice.Reference.PatternIds = []string{base.PatternId}
			choice.ReferenceSizing = &sizing
			choice.ArchitectureId = ptr(architectureID(group, base.Reference.ReferenceId, base.PatternId, string(base.Technology), fmt.Sprintf("%s/%d", variant.name, uplinks)))
			deficit := max(0, max(0, sizing.LeafCount-leaves)+max(0, sizing.SpineCount-spines)-flexible)
			findings := []c.KickoffPlanningIssue{}
			if deficit > 0 {
				finding := issue("network", "RUBIN_NCP_SWITCH_CAPACITY", variant.name,
					fmt.Sprintf("本方案需要 %d 台 Leaf、%d 台 Spine，按已登记角色还缺 %d 台兼容交换机 / Requires %d leaf and %d spine switches; the role-aware inventory is short by %d", sizing.LeafCount, sizing.SpineCount, deficit, sizing.LeafCount, sizing.SpineCount, deficit), deficit)
				finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute"), Required: ptr(sizing.LeafCount + sizing.SpineCount), Available: &sizing.StockedSwitches}
				findings = append(findings, finding)
			}
			wiringErr := scheduleErr
			if wiringErr == nil {
				wiringErr = qualifyRubinNCPSchedule(group, sizing, variant, devices, links.links, routes)
			}
			if wiringErr != nil {
				coverage := issue("network", "RUBIN_NCP_PHYSICAL_WIRING_REQUIRED", variant.name, wiringErr.Error(), 1)
				coverage.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute")}
				findings = append(findings, coverage)
			}
			choice.Feasible = ptr(len(findings) == 0)
			if len(findings) != 0 {
				choice.Findings = &findings
			} else {
				choice.Findings = nil
			}
			options = append(options, choice)
		}
	}
	slices.SortStableFunc(options, func(a, b c.KickoffComputeArchitectureChoice) int {
		return b.ReferenceSizing.StockedSwitches - a.ReferenceSizing.StockedSwitches
	})
	return append(options, slices.Delete(matrix, refIndex, refIndex+1)...)
}

// The chart gives exact lane counts, but only a qualified project schedule can
// bind them to physical OEM ports. Check every tray, leaf and spine in that scope.
func qualifyRubinNCPSchedule(group string, sizing c.KickoffComputeReferenceSizing, variant rubinNCPImplementation, devices map[string]device, links []pair, routes map[[4]string]c.KickoffOpticalShuffleRoute) error {
	if len(links) == 0 {
		return fmt.Errorf("定容已核算；缺当前 OEM 的端口与光路通道表 / Sizing is calculated; the selected OEM port and optical channel schedule is required")
	}
	type planeRail struct{ plane, rail int }
	type switchPlane struct {
		key   string
		plane int
	}
	type leafSlot struct{ su, plane, rail int }
	planesByTray := map[string]map[planeRail]bool{}
	leafUplinks := map[switchPlane]map[string]int{}
	spineLaneCount := map[switchPlane]int{}
	leafRail := map[switchPlane]int{}
	leafSU := map[string]int{}
	leafSlots := map[leafSlot]string{}
	leafPlanes := map[string]map[int]bool{}
	spinePlanes := map[string]map[int]bool{}
	var racks []string
	for _, d := range devices {
		if value(d.groupInput.NetworkGroup) == group && d.kind == "rack_scale_system" {
			racks = append(racks, d.key)
		}
	}
	if len(racks) != sizing.Racks {
		return fmt.Errorf("整柜实例与 NCP 定容不一致 / Rack instances do not match the NCP sizing scope")
	}
	slices.Sort(racks)
	rackSU := make(map[string]int, len(racks))
	for i, rack := range racks {
		rackSU[rack] = i/rubinRacksPerSU + 1
	}
	parse := func(value, prefix string, max int) int {
		value = strings.TrimSpace(strings.ToLower(value))
		value = strings.TrimSpace(strings.TrimPrefix(value, prefix))
		n, _ := strconv.Atoi(value)
		if n < 1 || n > max {
			return 0
		}
		return n
	}
	add := func(m map[string]map[int]bool, k string, p int) {
		if m[k] == nil {
			m[k] = map[int]bool{}
		}
		m[k][p] = true
	}
	for _, link := range links {
		if link.group != group {
			continue
		}
		plane := parse(link.planningPlane, "plane", sizing.Planes)
		a, b := devices[link.a], devices[link.b]
		ta, ha := scheduledComputeRole(a)
		tb, hb := scheduledComputeRole(b)
		if tb < ta {
			a, b, ta, tb, ha, hb = b, a, tb, ta, hb, ha
		}
		if plane == 0 || pairRate(link) != sizing.AccessLaneGbps*1_000_000_000 || (ha && tb != 1) || (!ha && (ta != 1 || tb != 2)) || hb {
			return fmt.Errorf("端接 %s ↔ %s 的平面、层级或 Lane 速率不符合该 NCP 设计 / Circuit %s ↔ %s is outside this NCP plane, tier, or lane-rate design", a.key, b.key, a.key, b.key)
		}
		var route c.KickoffOpticalShuffleRoute
		for _, paths := range [][2]string{{link.ap.TemplatePath, link.bp.TemplatePath}, {link.pa, link.pb}, {link.ap.TemplatePath, link.pb}, {link.pa, link.bp.TemplatePath}} {
			if r, ok := routes[[4]string{link.a, paths[0], link.b, paths[1]}]; ok {
				route = r
				break
			}
		}
		shuffleRequired := ha && sizing.AccessShuffle || !ha && sizing.UplinkShuffle
		trayOpticMissing := ha && (route.SourceOptic == nil && link.a == a.key || route.DestinationOptic == nil && link.b == a.key)
		if shuffleRequired && len(route.Panels) == 0 || !sizing.AccessShuffle && len(route.Panels) > 0 || trayOpticMissing {
			return fmt.Errorf("%s ↔ %s 缺少对应设计的 Shuffle 路径或托盘光模块映射 / %s ↔ %s is missing the applicable shuffle or tray optics mapping", a.key, b.key, a.key, b.key)
		}
		for _, d := range []device{a, b} {
			if d.kind == "switch" && !strings.EqualFold(str(Ext(d.model), "manufacturer_part_number"), variant.partNumber) {
				return fmt.Errorf("%s 不是本方案的 %s / %s is not the required %s", d.key, variant.name, d.key, variant.name)
			}
		}
		if ha {
			add(leafPlanes, b.key, plane)
			r := planeRail{plane, parse(link.rail, "rail", sizing.Rails)}
			leaf := switchPlane{b.key, plane}
			if planesByTray[a.key] == nil {
				planesByTray[a.key] = map[planeRail]bool{}
			}
			if r.rail == 0 || planesByTray[a.key][r] || leafRail[leaf] != 0 && leafRail[leaf] != r.rail {
				return fmt.Errorf("%s 存在缺失或重复的 Plane／Rail 分配 / %s has a missing or duplicate plane/rail assignment", a.key, a.key)
			}
			leafRail[leaf] = r.rail
			su := rackSU[a.parent]
			if su == 0 || leafSU[b.key] != 0 && leafSU[b.key] != su {
				return fmt.Errorf("%s 跨越参考设计的 SU 接入边界 / %s crosses the reference SU access boundary", b.key, b.key)
			}
			slot := leafSlot{su, plane, r.rail}
			if existing := leafSlots[slot]; existing != "" && existing != b.key {
				return fmt.Errorf("SU %d 的 Plane %d／Rail %d 接入了多个 Leaf / SU %d Plane %d Rail %d is split across multiple leaf switches", su, plane, r.rail, su, plane, r.rail)
			}
			leafSlots[slot] = b.key
			leafSU[b.key] = su
			planesByTray[a.key][r] = true
			continue
		}
		add(leafPlanes, a.key, plane)
		add(spinePlanes, b.key, plane)
		k := switchPlane{a.key, plane}
		if leafUplinks[k] == nil {
			leafUplinks[k] = map[string]int{}
		}
		leafUplinks[k][b.key]++
		spineLaneCount[switchPlane{b.key, plane}]++
	}
	trays := 0
	for _, d := range devices {
		if value(d.groupInput.NetworkGroup) != group || d.kind != "compute_tray" {
			continue
		}
		trays++
		if len(planesByTray[d.key]) != sizing.Planes*sizing.Rails {
			return fmt.Errorf("%s 未覆盖每个 Plane／Rail / %s does not cover every plane and rail", d.key, d.key)
		}
	}
	if trays != sizing.Racks*18 || len(leafPlanes) != sizing.LeafCount || len(spinePlanes) != sizing.SpineCount {
		return fmt.Errorf("托盘、Leaf 或 Spine 的实际端接范围与参考定容不一致 / Wired tray, leaf, or spine membership differs from reference sizing")
	}
	validPlaneGroup := func(planes map[int]bool) bool {
		if len(planes) != variant.planeSharing {
			return false
		}
		first := sizing.Planes
		for plane := range planes {
			first = min(first, plane)
		}
		if (first-1)%variant.planeSharing != 0 {
			return false
		}
		for plane := first; plane < first+variant.planeSharing; plane++ {
			if !planes[plane] {
				return false
			}
		}
		return true
	}
	spinesPerPlane := sizing.SpineCount / (sizing.Planes / variant.planeSharing)
	perPeer := sizing.UplinksPerLeaf / spinesPerPlane
	for key, planes := range leafPlanes {
		if leafSU[key] == 0 || !validPlaneGroup(planes) {
			return fmt.Errorf("%s 的 SU 接入或物理平面分组与参考不符 / %s has an invalid SU or physical plane group", key, key)
		}
		for plane := range planes {
			peers := leafUplinks[switchPlane{key, plane}]
			if len(peers) != spinesPerPlane {
				return fmt.Errorf("%s 的上联 Lane 未按参考均匀分配到 Spine / %s does not distribute uplink lanes across the reference spine set", key, key)
			}
			for _, lanes := range peers {
				if lanes != perPeer {
					return fmt.Errorf("%s 的上联 Lane 未按参考均匀分配到 Spine / %s does not distribute uplink lanes across the reference spine set", key, key)
				}
			}
		}
	}
	for key, planes := range spinePlanes {
		if !validPlaneGroup(planes) {
			return fmt.Errorf("%s 的 Spine 平面分组与参考不符 / %s has an invalid spine plane group", key, key)
		}
		for plane := range planes {
			if spineLaneCount[switchPlane{key, plane}] > 512 {
				return fmt.Errorf("%s 的 Spine ASIC 超过 512 条 Lane / %s exceeds the 512-lane spine ASIC radix", key, key)
			}
		}
	}
	return nil
}
