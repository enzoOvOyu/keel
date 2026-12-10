package planning

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

type opticalSplitterProfile struct {
	SourceOptic uuid.UUID `json:"source_optic_revision_id"`
	BranchOptic uuid.UUID `json:"branch_optic_revision_id"`
	MaxReachM   float32   `json:"max_reach_m"`
}

type opticalSplitter struct {
	fiber, source, branch cm.CmdbModelRevision
}

type plannedSplitter struct {
	branches map[int][]assemblyLink
	longest  map[int]float32
}

func indexOpticalSplitters(index *cableIndex) []opticalSplitter {
	var out []opticalSplitter
	for _, cable := range index.fibers {
		x := Ext(cable)
		if x["optical_splitter_profile"] == nil || str(x, "cable_topology") != "splitter" {
			continue
		}
		raw, _ := json.Marshal(x["optical_splitter_profile"])
		var profile opticalSplitterProfile
		if err := json.Unmarshal(raw, &profile); err != nil {
			continue
		}
		source, branch := index.models[profile.SourceOptic], index.models[profile.BranchOptic]
		a, b := splitterEnds(x)
		// Vendor-qualified optics are pinned; matching connectors alone cannot prove lanes or signaling.
		if source.ModelRevisionId == uuid.Nil || branch.ModelRevisionId == uuid.Nil ||
			opticConnector(source) != a || opticConnector(branch) != b ||
			str(Ext(source), "fiber_mode") != str(x, "fiber_mode") || str(Ext(branch), "fiber_mode") != str(x, "fiber_mode") ||
			profile.MaxReachM <= 0 || number(x, "length_m") <= 0 || number(x, "length_m") > profile.MaxReachM {
			continue
		}
		out = append(out, opticalSplitter{fiber: cable, source: source, branch: branch})
	}
	slices.SortFunc(out, func(a, b opticalSplitter) int {
		if lengthA, lengthB := number(Ext(a.fiber), "length_m"), number(Ext(b.fiber), "length_m"); lengthA != lengthB {
			if lengthA < lengthB {
				return -1
			}
			return 1
		}
		return strings.Compare(a.fiber.ModelRevisionId.String(), b.fiber.ModelRevisionId.String())
	})
	return out
}

func (s opticalSplitter) matchesEndpoints(e pair, index *cableIndex, devices map[string]device, in c.KickoffInteractiveInput) bool {
	a, b, port, branch := splitterPorts(e)
	if !isPlannedChannel(port) || isPlannedChannel(branch) || len(value(port.BreakoutModes)) != 1 {
		return false
	}
	mode := value(port.BreakoutModes)[0]
	spec, source := Ext(s.fiber), Ext(s.source)
	children := int(int64Number(spec, "branch_count"))
	rate := int64(mode.ChildSpeedBps)
	if children < 2 || int64Number(spec, "branch_speed_bps") != rate ||
		int64Number(source, "optical_port_count")*int64(children) != int64(mode.ChildCount) ||
		int64Number(source, "per_optical_port_speed_bps") != int64(children)*rate ||
		!supportsProtocol(s.source, e.technology) || !supportsProtocol(s.branch, e.technology) ||
		!opticalMethodFits(e, s.fiber, in) {
		return false
	}
	sourceShell, branchShell := index.endpointShell(devices[a], port), index.endpointShell(devices[b], branch)
	return pairRate(e) == int(rate) &&
		strings.EqualFold(value(port.Connector), str(source, "electrical_connector")) &&
		strings.EqualFold(value(branch.Connector), str(Ext(s.branch), "electrical_connector")) &&
		(sourceShell == "" || sourceShell == str(source, "cooling_shell")) &&
		(branchShell == "" || branchShell == str(Ext(s.branch), "cooling_shell"))
}

func (s opticalSplitter) plan(links []assemblyLink, index *cableIndex, devices map[string]device, seen map[string]uuid.UUID, in c.KickoffInteractiveInput, route func(pair, string) (float32, float32, string)) (plannedSplitter, bool) {
	first := links[0]
	cage, _, port, _ := splitterPorts(first.pair)
	if !s.matchesEndpoints(first.pair, index, devices, in) {
		return plannedSplitter{}, false
	}
	mode := value(port.BreakoutModes)[0]
	spec := Ext(s.fiber)
	children := int(int64Number(spec, "branch_count"))
	plan := plannedSplitter{branches: map[int][]assemblyLink{}, longest: map[int]float32{}}
	destinationRacks := map[int]string{}
	for _, link := range links {
		a, b, ap, bp := splitterPorts(link.pair)
		pins := index.pins(in, link.pair, devices[link.a], devices[link.b])
		if a != link.a {
			pins.a, pins.b = pins.b, pins.a
		}
		seenSource, seenBranch := seen[opticPhysicalKey(a, ap)], seen[opticPhysicalKey(b, bp)]
		_, channelPath, _ := strings.Cut(ap.TemplatePath, planningModePath)
		_, lane, _ := strings.Cut(channelPath, "/")
		channel, _ := strconv.Atoi(lane)
		if a != cage || link.technology != first.technology || link.plane != first.plane || isPlannedChannel(bp) ||
			index.ambiguousShell(devices[a], ap, link.pair) || index.ambiguousShell(devices[b], bp, link.pair) ||
			channel < 1 || channel > mode.ChildCount || !s.matchesEndpoints(link.pair, index, devices, in) ||
			!pins.allows(s.source.ModelRevisionId, s.branch.ModelRevisionId) ||
			(seenSource != uuid.Nil && seenSource != s.source.ModelRevisionId) ||
			(seenBranch != uuid.Nil && seenBranch != s.branch.ModelRevisionId) {
			return plannedSplitter{}, false
		}
		_, upper, basis := route(link.pair, "fiber")
		if basis == "unknown" || upper > number(spec, "length_m") {
			return plannedSplitter{}, false
		}
		// Two separate MPO exits on the same optic each take their own splitter.
		exit := (channel - 1) / children
		if rack := devices[b].rack; rack != "" {
			if previous := destinationRacks[exit]; previous != "" && previous != rack {
				return plannedSplitter{}, false
			}
			destinationRacks[exit] = rack
		}
		plan.branches[exit] = append(plan.branches[exit], link)
		plan.longest[exit] = max(plan.longest[exit], upper)
	}
	return plan, true
}

// The cage keeps one optical configuration. Each MPO exit can use a different
// catalog length within that configuration.
func (s opticalSplitter) shortestForExit(options []opticalSplitter, required float32) cm.CmdbModelRevision {
	x := Ext(s.fiber)
	for _, candidate := range options {
		if candidate.source.ModelRevisionId != s.source.ModelRevisionId ||
			candidate.branch.ModelRevisionId != s.branch.ModelRevisionId {
			continue
		}
		c := Ext(candidate.fiber)
		if number(c, "length_m") >= required &&
			int64Number(c, "branch_count") == int64Number(x, "branch_count") &&
			int64Number(c, "branch_speed_bps") == int64Number(x, "branch_speed_bps") &&
			str(c, "fiber_mode") == str(x, "fiber_mode") && str(c, "polarity") == str(x, "polarity") {
			return candidate.fiber
		}
	}
	return s.fiber
}

func splitterPorts(e pair) (string, string, cm.CmdbPortTemplate, cm.CmdbPortTemplate) {
	if isPlannedChannel(e.ap) {
		return e.a, e.b, e.ap, e.bp
	}
	return e.b, e.a, e.bp, e.ap
}

func selectOpticalSplitters(pairs []pair, records []c.KickoffPlanningRecord, index *cableIndex, in c.KickoffInteractiveInput, devices map[string]device, opticRows map[uuid.UUID]*opticBOM, seen map[string]uuid.UUID, catalog []cm.CmdbModelRevision, route func(pair, string) (float32, float32, string)) ([]c.KickoffPlanningRecord, int, float32, float32) {
	options := indexOpticalSplitters(index)
	if len(options) == 0 {
		return nil, 0, 0, 0
	}
	pending := map[string]*c.KickoffPlanningRecord{}
	for i := range records {
		if records[i].Status == "assembly_required" {
			pending[records[i].RecordKey] = &records[i]
		}
	}
	if len(pending) == 0 {
		return nil, 0, 0, 0
	}
	groups, use := map[string][]assemblyLink{}, map[string]int{}
	for _, e := range pairs {
		if isPlannedChannel(e.ap) {
			use[opticPhysicalKey(e.a, e.ap)]++
		}
		if isPlannedChannel(e.bp) {
			use[opticPhysicalKey(e.b, e.bp)]++
		}
		if r := pending["40-"+plannedConnectionKey(e)]; r != nil && isPlannedChannel(e.ap) != isPlannedChannel(e.bp) {
			groups[assemblyAnchor(e)] = append(groups[assemblyAnchor(e)], assemblyLink{e, r})
		}
	}
	bom := map[uuid.UUID]*c.KickoffPlanningRecord{}
	selected, meters, slack := 0, float32(0), float32(0)
	rules := newMaterialPolicy(in, index)
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		links := groups[key]
		_, _, parent, _ := splitterPorts(links[0].pair)
		if len(links) != use[key] || len(value(parent.BreakoutModes)) != 1 {
			continue
		}
		use := linkApplication(links[0].pair, devices[links[0].a], devices[links[0].b])
		source, branch, _, _ := splitterPorts(links[0].pair)
		allowed := options
		if len(rules.stock)+len(rules.families) > 0 {
			allowed = slices.DeleteFunc(slices.Clone(options), func(o opticalSplitter) bool {
				return !rules.allows("cable", use, o.fiber) || !rules.opticAllowed(use, devices[source], o.source) || !rules.opticAllowed(use, devices[branch], o.branch)
			})
		}
		for _, option := range allowed {
			picked, ok := option.plan(links, index, devices, seen, in, route)
			if !ok {
				continue
			}
			for exit, branches := range picked.branches {
				fiber := option.shortestForExit(allowed, picked.longest[exit])
				id, length := fiber.ModelRevisionId, number(Ext(fiber), "length_m")
				if bom[id] == nil {
					bom[id] = &c.KickoffPlanningRecord{RecordKey: "52-optical-splitter:" + id.String(), Kind: "bom", Label: cableRevisionLabel(fiber), ModelRevisionId: &id, Quantity: ptr(0), LengthM: &length, Status: "conditional_sku", QuantityBasis: ptr(c.KickoffPlanningRecordQuantityBasisCatalogSku), ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKind("cable")), Message: ptr(qualificationConditions(fiber))}
				}
				*bom[id].Quantity++
				meters += length
				slack += length - picked.longest[exit]
				for _, link := range branches {
					a, b := option.source, option.branch
					if !isPlannedChannel(link.ap) {
						a, b = b, a
					}
					addOpticBOM(opticRows, seen, opticPhysicalKey(link.a, link.ap), a, link.plane, false, catalog)
					addOpticBOM(opticRows, seen, opticPhysicalKey(link.b, link.bp), b, link.plane, false, catalog)
					setAssemblyMember(link, fmt.Sprintf("%s/mpo-%d", key, exit+1), fiber, length, route)
					planning := value(link.record.Item.Attributes.Engineering)
					opticalModuleRefs(planning, opticalAssembly{a: a, b: b})
					planning["optics.a.port_name"], _ = modeParent(link.ap)
					planning["optics.b.port_name"], _ = modeParent(link.bp)
					selected++
				}
			}
			break
		}
	}
	out := make([]c.KickoffPlanningRecord, 0, len(bom))
	for _, row := range bom {
		out = append(out, *row)
	}
	return out, selected, meters, slack
}
