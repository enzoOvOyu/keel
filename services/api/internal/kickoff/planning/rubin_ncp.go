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

const (
	rubinDualReference = "vera-rubin-nvl72-ncp-dual"
	rubinNCPReference  = "vera-rubin-nvl72-ncp"
	rubinRacksPerSU    = 14
	rubinTraysPerRack  = 18
	rubinTrayOpticOPN  = "980-9IAJ0-00XM00"
)

func IsRubinReferenceOptic(model cm.CmdbModelRevision) bool {
	return strings.EqualFold(str(Ext(model), "manufacturer_part_number"), rubinTrayOpticOPN)
}

// Reference coordinates in #1151654 pp. 29–32 and CVT vr200_octoplane.
// Cage is the slide's physical OSFP ordinal. A CVT/OEM alias remains separate.
type rubinTrayLane struct{ cage, mpo, lane, cx9, gpu int }

func rubinNCPTrayLane(plane, rail int) rubinTrayLane {
	// Each GPU uses two CX9 ASICs, one per four-plane group. Each
	// enabled cage combines the four-lane halves of two adjacent ASICs.
	cage := 1 + 4*((rail-1)/2) + 2*((plane-1)/4)
	half := (rail - 1) % 2
	return rubinTrayLane{cage: cage, mpo: cage + half, lane: 1 + half*4 + (plane-1)%4,
		cx9: cage + half, gpu: rail}
}

func (lane rubinTrayLane) templatePath() string {
	return fmt.Sprintf("cluster/OSFP%d%s8x200G/%d", lane.cage, planningModePath, lane.lane)
}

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
func rubinNCPSizing(racks int, variant rubinNCPImplementation, uplinks int, document ...skill.DocumentSwitch) c.KickoffComputeReferenceSizing {
	planes, rails, lanesPerASIC, traysPerRack, racksPerSU, laneGbps := 8, 4, 512, rubinTraysPerRack, rubinRacksPerSU, 200
	optics := "pluggable"
	if variant.accessShuffle && variant.name == "SN6810-LD" {
		optics = "single_asic_cpo"
	} else if !variant.accessShuffle {
		optics = "multi_asic_cpo"
	}
	if len(document) > 0 {
		d := document[0]
		planes, rails, lanesPerASIC, traysPerRack, racksPerSU, laneGbps = d.Planes, d.Rails, d.Radix, d.TraysPerRack, d.RacksPerSU, d.LaneGbps
		optics = d.Optics
	}
	units := (racks + racksPerSU - 1) / racksPerSU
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
	trayLanes := make([]c.KickoffReferenceTrayLane, 0, planes*rails)
	for rail := 1; rail <= rails; rail++ {
		for plane := 1; plane <= planes; plane++ {
			lane := rubinNCPTrayLane(plane, rail)
			trayLanes = append(trayLanes, c.KickoffReferenceTrayLane{Plane: plane, Rail: rail,
				Cage: lane.cage, Mpo: lane.mpo, Lane: lane.lane, Cx9: lane.cx9, Gpu: lane.gpu})
		}
	}
	if len(document) > 0 {
		trayLanes = slices.Clone(document[0].TrayLanes)
	}
	return c.KickoffComputeReferenceSizing{
		DocumentId: "1151654", DocumentRevision: "2026-08-12", SourcePages: pages,
		PlanesPerSwitch: ptr(variant.planeSharing), LaneRadixPerPlane: ptr(lanesPerASIC), OpticalTechnology: ptr(c.KickoffComputeReferenceSizingOpticalTechnology(optics)),
		Implementation: variant.name, Racks: racks, RacksPerSu: racksPerSU, UnitCount: units,
		Planes: planes, Rails: rails, LeafCount: logicalLeaves * physicalGroups,
		SpineCount: perPlaneSpines * physicalGroups, AccessLaneGbps: laneGbps,
		AccessShuffle: variant.accessShuffle, UplinkShuffle: variant.accessShuffle && units >= 33,
		UplinksPerLeaf: uplinks, TrayLanes: &trayLanes,
		TrayOpticPartNumber: ptr(rubinTrayOpticOPN), TrayOpticCount: ptr(racks * traysPerRack * 4),
		PlannedAccessLanes: ptr(racks * traysPerRack * planes * rails), NominalTrayAccessGbps: ptr(planes * rails * laneGbps),
		ConvergedTwoTierMaxSu: ptr(4), ConvergedReferenceMaxSu: ptr(32),
		Southbound: &c.KickoffSouthboundReference{
			Dpu: "BlueField-4", PortsPerTray: 2, PortGbps: 400, SourcePages: []int{41, 42, 43},
		},
		NvlinkDomain: &c.KickoffNVLinkReferenceDomain{
			Generation: 6, GpuPackages: 72, ComputeTrays: traysPerRack, VeraCpus: 36,
			SwitchTrays: 9, NvswitchAsics: 36, SourcePages: []int{12, 13, 14},
		},
	}
}

// Resolve NCP from the same exact inventory as the rest of the generation.
// A verified schedule has a unique wiring identity. Material and endpoint
// findings remain attached to the generation when physical compilation fails.
// A fully sized reference can be selected for planning while its physical
// optical paths are still pending. Publication continues to require all paths.
func selectableRubinReference(choice c.KickoffComputeArchitectureChoice) bool {
	findings := value(choice.Findings)
	s := choice.ReferenceSizing
	if s == nil || len(findings) != 1 || findings[0].Code != "RUBIN_NCP_PHYSICAL_WIRING_REQUIRED" {
		return false
	}
	// A topology envelope alone cannot drive the wiring compiler. Every planned plane/rail must resolve to a tray lane.
	if s.Planes <= 0 || s.Rails <= 0 || s.LeafCount <= 0 || s.SpineCount <= 0 || s.AccessLaneGbps <= 0 || len(value(s.TrayLanes)) != s.Planes*s.Rails {
		return false
	}
	coords := make(map[[2]int]bool, len(value(s.TrayLanes)))
	sockets := make(map[[3]int]bool, len(value(s.TrayLanes)))
	for _, lane := range value(s.TrayLanes) {
		k, port := [2]int{lane.Plane, lane.Rail}, [3]int{lane.Cage, lane.Mpo, lane.Lane}
		if lane.Plane < 1 || lane.Plane > s.Planes || lane.Rail < 1 || lane.Rail > s.Rails || lane.Cage < 1 || lane.Mpo < 1 || lane.Lane < 1 || coords[k] || sockets[port] {
			return false
		}
		coords[k], sockets[port] = true, true
	}
	return true
}

func ResolveRubinReferenceChoices(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffInteractiveInput, []c.KickoffPlanningReferenceChoices) {
	groups := map[string]bool{}
	for _, group := range in.DeviceGroups {
		model := models[value(group.ModelRevisionId)]
		if group.AssetType == "rack_scale_system" && slices.ContainsFunc(
			skill.MatchingHardwareReferences(model.ModelId, model.VariantId, group.AssetType, 1, "roce"),
			func(choice c.KickoffComputeArchitectureChoice) bool {
				return choice.Reference.ReferenceId == rubinNCPReference
			}) {
			groups[value(group.NetworkGroup)] = true
		}
	}
	var result []c.KickoffPlanningReferenceChoices
	in = applyRubinOpticDefaults(in, models, groups)
	activated := map[string]bool{}
	site := value(in.SiteConstraints)
	requirements := slices.Clone(value(site.NetworkRequirements))
	for _, group := range slices.Sorted(maps.Keys(groups)) {
		i := slices.IndexFunc(requirements, func(req c.KickoffSiteNetworkRequirement) bool {
			return req.NetworkGroup == group && req.Plane == "compute"
		})
		if (i < 0 || requirements[i].ComputeTechnology == nil) && in.NetworkTechnology == "infiniband" ||
			i >= 0 && value(requirements[i].ComputeTechnology) == c.KickoffGroupInfiniBand {
			continue
		}
		options := slices.DeleteFunc(architectureOptions(in, group, models, false),
			func(choice c.KickoffComputeArchitectureChoice) bool {
				return choice.ReferenceSizing == nil && choice.ReferenceLayout == nil
			})
		if len(options) == 0 {
			continue
		}
		result = append(result, c.KickoffPlanningReferenceChoices{NetworkGroup: group, Choices: options})
		if i >= 0 && requirements[i].ComputeArchitectureId != nil {
			activated[group] = value(requirements[i].ComputeReference) == rubinNCPReference
			continue
		}
		qualified := slices.IndexFunc(options, func(choice c.KickoffComputeArchitectureChoice) bool {
			return SelectableArchitecture(choice)
		})
		if qualified < 0 {
			continue
		}
		if i < 0 {
			i = len(requirements)
			requirements = append(requirements, c.KickoffSiteNetworkRequirement{NetworkGroup: group, Plane: "compute"})
		}
		choice := options[qualified]
		requirements[i].ComputeArchitectureId = choice.ArchitectureId
		requirements[i].ComputeReference = &choice.Reference.ReferenceId
		requirements[i].ComputeTechnology = ptr(c.KickoffGroupRoCE)
		requirements[i].ComputePattern = ptr(c.KickoffSiteNetworkRequirementComputePattern(choice.PatternId))
		activated[group] = choice.Reference.ReferenceId == rubinNCPReference
	}
	if len(result) > 0 {
		site.NetworkRequirements = &requirements
		in.SiteConstraints = &site
	}
	return applyRubinSwitchModes(in, models, activated), result
}

// The reference VR200 template names its actual MPO halves and electrical
// lanes. Derive the transceiver attachment for that template. OEM aliases,
// panels and Fiber SKUs still come from their published profiles.
func applyRubinOpticDefaults(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, groups map[string]bool) c.KickoffInteractiveInput {
	if len(groups) == 0 || len(value(value(in.SiteConstraints).OpticalShuffleRoutes)) == 0 {
		return in
	}
	var modelID uuid.UUID
	for id, model := range models {
		if IsRubinReferenceOptic(model) {
			if modelID != uuid.Nil {
				return in // Multiple revisions need the project's explicit selection.
			}
			modelID = id
		}
	}
	if modelID == uuid.Nil {
		return in
	}
	byKey := map[string]string{}
	mappings := map[string]map[[2]int]rubinTrayLane{}
	reqs := networkRequirements(in.SiteConstraints)
	for _, group := range in.DeviceGroups {
		if group.AssetType == "rack_scale_system" && groups[value(group.NetworkGroup)] {
			byKey[group.GroupKey] = group.GroupKey
			network := value(group.NetworkGroup)
			selected := value(reqs[networkRequirementKey{network, "compute"}].ComputeArchitectureId)
			for _, design := range skill.ProgramSwitches(models[value(group.ModelRevisionId)]) {
				if len(design.TrayLanes) == 0 {
					continue
				}
				byCoordinate := make(map[[2]int]rubinTrayLane, len(design.TrayLanes))
				for _, l := range design.TrayLanes {
					byCoordinate[[2]int{l.Plane, l.Rail}] = rubinTrayLane{cage: l.Cage, mpo: l.Mpo, lane: l.Lane, cx9: l.Cx9, gpu: l.Gpu}
				}
				matches := func(budget int) bool {
					return selected == architectureID(network, rubinNCPReference, "roce-rail-leaf-spine", "roce", fmt.Sprintf("%s/%d", design.Name, budget))
				}
				if matches(design.Uplinks) || matches(256) {
					mappings[group.GroupKey] = byCoordinate
					break
				}
				// Until a switch design is selected, bind only coordinates shared
				// by every implementation in the published document program.
				if common, ok := mappings[group.GroupKey]; ok {
					maps.DeleteFunc(common, func(k [2]int, lane rubinTrayLane) bool { return byCoordinate[k] != lane })
				} else {
					mappings[group.GroupKey] = byCoordinate
				}
			}
		}
	}
	attach := func(device, port string, plane, rail int) *c.KickoffOpticalShuffleOptic {
		group, ok := scheduledDeviceGroup(device, byKey)
		if !ok {
			return nil
		}
		expected := rubinNCPTrayLane(plane, rail)
		if table, exists := mappings[group]; exists {
			expected, ok = table[[2]int{plane, rail}]
			if !ok {
				return nil
			}
		}
		if port != expected.templatePath() {
			return nil
		}
		return &c.KickoffOpticalShuffleOptic{ModelRevisionId: modelID, ConnectorOrdinal: 1 + (expected.lane-1)/4,
			OpticalChannel: 1 + (expected.lane-1)%4}
	}
	site := value(in.SiteConstraints)
	routes := slices.Clone(value(site.OpticalShuffleRoutes))
	for i := range routes {
		route := &routes[i]
		if route.PlannedCompute == nil || route.PlannedCompute.LineRateBps != 200_000_000_000 {
			continue
		}
		plane := rubinCoordinate(route.PlannedCompute.Plane, "plane", 8)
		rail := rubinCoordinate(value(route.PlannedCompute.Rail), "rail", 4)
		if plane == 0 || rail == 0 {
			continue
		}
		if route.SourceOptic == nil {
			route.SourceOptic = attach(route.SourceDevice, route.SourcePort, plane, rail)
		}
		if route.DestinationOptic == nil {
			route.DestinationOptic = attach(route.DestinationDevice, route.DestinationPort, plane, rail)
		}
	}
	site.OpticalShuffleRoutes = &routes
	in.SiteConstraints = &site
	return in
}

func rubinCoordinate(value, prefix string, highest int) int {
	value = strings.TrimSpace(strings.ToLower(value))
	if remainder, found := strings.CutPrefix(value, prefix); found {
		value = remainder
	} else {
		value = strings.TrimPrefix(value, prefix[:1])
	}
	n, _ := strconv.Atoi(strings.TrimLeft(value, " _-"))
	if n < 1 || n > highest {
		return 0
	}
	return n
}

func applyRubinSwitchModes(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, groups map[string]bool) c.KickoffInteractiveInput {
	if len(groups) == 0 {
		return in
	}
	in.DeviceGroups = slices.Clone(in.DeviceGroups)
	for i, group := range in.DeviceGroups {
		if !groups[value(group.NetworkGroup)] || !computeSwitchGroup(group) || len(value(group.PortModes)) > 0 {
			continue
		}
		model := models[value(group.ModelRevisionId)]
		switch str(Ext(model), "manufacturer_part_number") {
		case "920-9N62F-00LI-GC1", "920-9N64K-00LI-GC0":
			modes := compatibleSwitchModes(model, map[int]bool{200_000_000_000: true})
			if len(modes) > 0 {
				in.DeviceGroups[i].PortModes = &modes
			}
		}
	}
	return in
}

func applyRubinTrayMode(model cm.CmdbModelRevision) cm.CmdbModelRevision {
	var modes []c.KickoffPlanningPortMode
	for _, port := range value(model.PortTemplates) {
		for _, mode := range value(port.BreakoutModes) {
			if mode.ModeName == "8x200G" && mode.SourceSoftware == "NVIDIA NCP 1151654 / CVT vr200_octoplane" {
				modes = append(modes, c.KickoffPlanningPortMode{TemplatePath: port.TemplatePath, ModeName: mode.ModeName})
			}
		}
	}
	if len(modes) > 0 {
		model, _ = planningModel(c.KickoffInteractiveDeviceGroup{PortModes: &modes}, model)
	}
	return model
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
	hasSchedule := scheduledComputeGroups(in)[group]
	var options []c.KickoffComputeArchitectureChoice
	variants := rubinNCPImplementations
	docRules := map[string][]skill.DocumentSwitch{}
	for _, host := range in.DeviceGroups {
		if value(host.NetworkGroup) != group || host.AssetType != "rack_scale_system" {
			continue
		}
		switches := skill.ProgramSwitches(models[value(host.ModelRevisionId)])
		if len(switches) == 0 {
			continue
		}
		variants = nil
		for _, sw := range switches {
			// This wiring operator maps the four-plane ASIC group in the eight-plane design.
			if sw.PartNumber == "" || sw.RacksPerSU < 1 || sw.MaximumSU < 1 || sw.TraysPerRack < 1 || sw.LaneGbps != 200 || sw.Radix < 2 || sw.Rails != 4 || sw.Planes != 8 || sw.Uplinks < 1 ||
				sw.RacksPerSU*sw.TraysPerRack+sw.Uplinks > sw.Radix || (sw.PlanesPerChassis != 1 && sw.PlanesPerChassis != 4) ||
				racks < sw.RacksPerSU || racks > sw.MaximumSU*sw.RacksPerSU || ((racks+sw.RacksPerSU-1)/sw.RacksPerSU)*sw.Rails > sw.Radix {
				continue
			}
			variants = append(variants, rubinNCPImplementation{sw.Name, sw.PartNumber, sw.PlanesPerChassis, sw.AccessShuffle})
			docRules[sw.Name] = []skill.DocumentSwitch{sw}
		}
		break
	}
	for _, variant := range variants {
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
		doc := docRules[variant.name]
		if len(doc) > 0 {
			budgets[0] = doc[0].Uplinks
		}
		if racks == 16*rubinRacksPerSU && variant.accessShuffle {
			budgets = append(budgets, 256)
		}
		for _, uplinks := range budgets {
			sizing := rubinNCPSizing(racks, variant, uplinks, doc...)
			if len(doc) > 0 {
				pages := doc[0].Pages
				sizing.SourcePages = slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(sizing.SourcePages), pages...))))
			}
			sizing.StockedSwitches = leaves + spines + flexible
			choice := base
			choice.Reference.ScalableUnitSize = sizing.RacksPerSu
			choice.Reference.PatternIds = []string{base.PatternId}
			choice.ReferenceSizing = &sizing
			groups := rubinCandidateDeviceGroups(in, models, group, variant, sizing.LeafCount-leaves, sizing.SpineCount-spines)
			choice.DeviceGroups = &groups
			choice.ArchitectureId = ptr(architectureID(group, base.Reference.ReferenceId, base.PatternId, string(base.Technology), fmt.Sprintf("%s/%d", variant.name, uplinks)))
			deficit := max(0, max(0, sizing.LeafCount-leaves)+max(0, sizing.SpineCount-spines)-flexible)
			findings := []c.KickoffPlanningIssue{}
			if deficit > 0 {
				finding := issue("network", "RUBIN_NCP_SWITCH_CAPACITY", variant.name,
					fmt.Sprintf("本方案需要 %d 台 Leaf、%d 台 Spine，按已登记角色还缺 %d 台兼容交换机 / Requires %d leaf and %d spine switches; the role-aware inventory is short by %d", sizing.LeafCount, sizing.SpineCount, deficit, sizing.LeafCount, sizing.SpineCount, deficit), deficit)
				finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute"), Required: ptr(sizing.LeafCount + sizing.SpineCount), Available: &sizing.StockedSwitches}
				findings = append(findings, finding)
			}
			req := networkRequirements(in.SiteConstraints)[networkRequirementKey{group, "compute"}]
			if minimum := value(req.MinimumNodeAccessGbps); minimum > value(sizing.NominalTrayAccessGbps) {
				findings = append(findings, issue("network", "RUBIN_NCP_TRAY_RATE_LIMIT", group,
					fmt.Sprintf("托盘参考单向线速为 %d Gbps，低于本期 %d Gbps 要求 / Reference tray line rate is %d Gbps, below the requested %d Gbps",
						value(sizing.NominalTrayAccessGbps), minimum, value(sizing.NominalTrayAccessGbps), minimum), 1))
			}
			if sizing.UnitCount > value(sizing.ConvergedReferenceMaxSu) && siteStorageModes(in.SiteConstraints)[group] == "converged" {
				findings = append(findings, issue("network", "RUBIN_NCP_CONVERGED_SCALE", group,
					"本期融合存储与管理网超过 NCP 参考范围 32 SU，需要对应规模的南北向设计 / This converged storage and management fabric exceeds the 32-SU NCP reference and needs its own scale-out design", 1))
			}
			var wiringErr error
			if !hasSchedule && deficit == 0 {
				if err := rubinReferencePortInputs(in, group, choice, models); err != nil {
					findings = append(findings, issue("network", "RUBIN_REFERENCE_PORT_PROFILE_REQUIRED", variant.name, err.Error(), 1))
				}
			}
			if !hasSchedule || deficit > 0 {
				wiringErr = qualifyRubinNCPSchedule(group, sizing, variant, nil, nil, nil)
			} else {
				wiringErr = validateRubinCandidateSchedule(in, group, choice, variant, models)
			}
			if wiringErr != nil {
				code := "RUBIN_NCP_PHYSICAL_WIRING_REQUIRED"
				if hasSchedule && deficit == 0 {
					code = "RUBIN_NCP_PHYSICAL_WIRING_INVALID"
				}
				coverage := issue("network", code, variant.name, wiringErr.Error(), 1)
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
		rank := func(option c.KickoffComputeArchitectureChoice) int {
			if value(option.Feasible) {
				return 2
			}
			if selectableRubinReference(option) {
				return 1
			}
			return 0
		}
		if difference := rank(b) - rank(a); difference != 0 {
			return difference
		}
		return b.ReferenceSizing.StockedSwitches - a.ReferenceSizing.StockedSwitches
	})
	return append(options, slices.Delete(matrix, refIndex, refIndex+1)...)
}

// Qualify against the candidate's effective inventory. An uploaded schedule may
// refer to the Leaf/Spine keys allocated from the original, unassigned BOM.
func validateRubinCandidateSchedule(in c.KickoffInteractiveInput, group string, choice c.KickoffComputeArchitectureChoice, variant rubinNCPImplementation, models map[uuid.UUID]cm.CmdbModelRevision) error {
	scoped := computeRoutesForCandidate(in, group, choice)
	if len(scoped) == 0 {
		return qualifyRubinNCPSchedule(group, *choice.ReferenceSizing, variant, nil, nil, nil)
	}
	in = setRubinDesignGroup(in, group, choice)
	in.SiteConstraints.OpticalShuffleRoutes = &scoped
	groups := map[string]bool{group: true}
	in = applyRubinOpticDefaults(in, models, groups)
	in = applyRubinSwitchModes(in, models, groups)
	devices, _ := planningDevices(in, models, Policy(in))
	schedule, err := scheduleOpticalCompute(devices, in.SiteConstraints)
	if err != nil {
		return err
	}
	byDevice := make(map[string]device, len(devices))
	for _, d := range devices {
		byDevice[d.key] = d
	}
	routes := make(map[[4]string]c.KickoffOpticalShuffleRoute, len(scoped))
	for _, route := range scoped {
		routes[[4]string{route.SourceDevice, route.SourcePort, route.DestinationDevice, route.DestinationPort}] = route
	}
	if err := qualifyRubinNCPSchedule(group, *choice.ReferenceSizing, variant, byDevice, schedule.links, routes); err != nil {
		return err
	}
	_, err = routeOpticalShuffle(in, devices, schedule.links, makeCableIndex(slices.Collect(maps.Values(models)), nil))
	return err
}

// Allocate unassigned, interchangeable BOM stock against exact reference
// roles. Explicit placement and named roles remain attached to their groups.
// The newly named groups describe a candidate; the uploaded BOM stays intact.
func rubinCandidateDeviceGroups(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, networkGroup string, variant rubinNCPImplementation, leafNeeded, spineNeeded int) []c.KickoffInteractiveDeviceGroup {
	var groups []c.KickoffInteractiveDeviceGroup
	seen := make(map[string]bool, len(in.DeviceGroups))
	for _, group := range in.DeviceGroups {
		seen[group.GroupKey] = true
	}
	needed := map[string]int{"leaf": max(0, leafNeeded), "spine": max(0, spineNeeded)}
	for _, group := range in.DeviceGroups {
		if value(group.NetworkGroup) != networkGroup {
			continue
		}
		if !computeSwitchGroup(group) {
			groups = append(groups, group)
			continue
		}
		if !strings.EqualFold(str(Ext(models[value(group.ModelRevisionId)]), "manufacturer_part_number"), variant.partNumber) {
			continue
		}
		role := switchGroupRole(group)
		if role != "" && role != "unassigned" || (group.FixedUStart != nil || len(value(group.FixedUPositions)) > 0) {
			groups = append(groups, group)
			continue
		}
		for _, role := range []string{"leaf", "spine"} {
			count := min(group.Quantity, needed[role])
			if count == 0 {
				continue
			}
			allocated := group
			allocated.Quantity, allocated.Role = count, &role
			allocated.GroupKey = group.GroupKey + "-" + role
			for serial := 2; seen[allocated.GroupKey]; serial++ {
				allocated.GroupKey = fmt.Sprintf("%s-%s-%d", group.GroupKey, role, serial)
			}
			seen[allocated.GroupKey] = true
			groups = append(groups, allocated)
			group.Quantity -= count
			needed[role] -= count
		}
	}
	return groups
}

// The chart gives exact lane counts, but only a qualified project schedule can
// bind them to physical OEM ports. Check every tray, leaf and spine in that scope.
func qualifyRubinNCPSchedule(group string, sizing c.KickoffComputeReferenceSizing, variant rubinNCPImplementation, devices map[string]device, links []pair, routes map[[4]string]c.KickoffOpticalShuffleRoute) error {
	if len(links) == 0 {
		if sizing.AccessShuffle {
			return fmt.Errorf("接入需要实际 Shuffle 面板料号、通道表和两端光纤料号 / Access requires the selected shuffle panel, channel map and fiber SKUs")
		}
		return fmt.Errorf("直连接入需要本期 MMC-16 ↔ MPO 光纤料号、通道与端口映射 / Direct access requires the project MMC-16 to MPO fiber SKU, channel and endpoint mapping")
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
	if len(racks) != sizing.Racks || sizing.RacksPerSu <= 0 {
		return fmt.Errorf("整柜实例与 NCP 定容不一致 / Rack instances do not match the NCP sizing scope")
	}
	slices.Sort(racks)
	rackSU := make(map[string]int, len(racks))
	for i, rack := range racks {
		rackSU[rack] = i/sizing.RacksPerSu + 1
	}
	add := func(m map[string]map[int]bool, k string, p int) {
		if m[k] == nil {
			m[k] = map[int]bool{}
		}
		m[k][p] = true
	}
	expectedTrayPaths := map[[2]int]string{}
	for _, lane := range value(sizing.TrayLanes) {
		expectedTrayPaths[[2]int{lane.Plane, lane.Rail}] = rubinTrayLane{cage: lane.Cage, lane: lane.Lane}.templatePath()
	}
	for _, link := range links {
		if link.group != group {
			continue
		}
		plane := rubinCoordinate(link.planningPlane, "plane", sizing.Planes)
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
		switch {
		case shuffleRequired && len(route.Panels) == 0:
			return fmt.Errorf("%s ↔ %s 需登记外置 Shuffle 的面板通道 / %s ↔ %s requires the external shuffle panel channels", a.key, b.key, a.key, b.key)
		case !sizing.AccessShuffle && len(route.Panels) > 0:
			return fmt.Errorf("%s ↔ %s 的接线表包含外置面板，与 %s 直连方案不符 / %s ↔ %s includes an external panel on the %s direct path", a.key, b.key, sizing.Implementation, a.key, b.key, sizing.Implementation)
		case trayOpticMissing:
			return fmt.Errorf("%s ↔ %s 缺少托盘光模块到端口的映射 / %s ↔ %s is missing the tray optic to port mapping", a.key, b.key, a.key, b.key)
		}
		for _, d := range []device{a, b} {
			if d.kind == "switch" && !strings.EqualFold(str(Ext(d.model), "manufacturer_part_number"), variant.partNumber) {
				return fmt.Errorf("%s 不是本方案的 %s / %s is not the required %s", d.key, variant.name, d.key, variant.name)
			}
		}
		if ha {
			add(leafPlanes, b.key, plane)
			r := planeRail{plane, rubinCoordinate(link.rail, "rail", sizing.Rails)}
			leaf := switchPlane{b.key, plane}
			if planesByTray[a.key] == nil {
				planesByTray[a.key] = map[planeRail]bool{}
			}
			if r.rail == 0 || planesByTray[a.key][r] || leafRail[leaf] != 0 && leafRail[leaf] != r.rail {
				return fmt.Errorf("%s 存在缺失或重复的 Plane／Rail 分配 / %s has a missing or duplicate plane/rail assignment", a.key, a.key)
			}
			trayPort := link.ap.TemplatePath
			if link.b == a.key {
				trayPort = link.bp.TemplatePath
			}
			if strings.HasPrefix(trayPort, "cluster/OSFP") && strings.Contains(trayPort, planningModePath+"8x200G/") &&
				trayPort != expectedTrayPaths[[2]int{plane, r.rail}] {
				return fmt.Errorf("%s 的 %s 与参考 Plane／Rail 映射不一致 / %s port %s does not match the reference plane/rail", a.key, trayPort, a.key, trayPort)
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
	if trays != sizing.Racks*rubinTraysPerRack || len(leafPlanes) != sizing.LeafCount || len(spinePlanes) != sizing.SpineCount {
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

func computeRoutesForCandidate(in c.KickoffInteractiveInput, group string, choice c.KickoffComputeArchitectureChoice) []c.KickoffOpticalShuffleRoute {
	byKey := make(map[string]string, len(in.DeviceGroups))
	for _, d := range in.DeviceGroups {
		byKey[d.GroupKey] = value(d.NetworkGroup)
	}
	for _, d := range value(choice.DeviceGroups) {
		byKey[d.GroupKey] = group
	}
	var scoped []c.KickoffOpticalShuffleRoute
	for _, route := range value(value(in.SiteConstraints).OpticalShuffleRoutes) {
		if route.PlannedCompute == nil {
			continue
		}
		a, aOK := scheduledDeviceGroup(route.SourceDevice, byKey)
		b, bOK := scheduledDeviceGroup(route.DestinationDevice, byKey)
		if aOK && a == group || bOK && b == group {
			scoped = append(scoped, route)
		}
	}
	return scoped
}
