package planning

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

type assemblyLink struct {
	pair
	record *c.KickoffPlanningRecord
}

// Check the catalog shape before routing any of a breakout cable's branches.
func channelCableFits(e pair, m cm.CmdbModelRevision, in c.KickoffInteractiveInput) bool {
	if !isPlannedChannel(e.ap) && !isPlannedChannel(e.bp) {
		return false
	}
	_, _, parent, _ := splitterPorts(e)
	if len(value(parent.BreakoutModes)) != 1 {
		return false
	}
	mode := value(parent.BreakoutModes)[0]
	x := Ext(m)
	if !supportsProtocol(m, e.technology) || (!isManagementPlane(e.plane) && !methodAllows(m, in)) ||
		number(x, "length_m") <= 0 || int64Number(x, "aggregate_speed_bps") != int64(mode.ChildSpeedBps)*int64(mode.ChildCount) {
		return false
	}
	a, b := splitterEnds(x)
	if connectorKey(a, b) != connectorKey(value(e.ap.Connector), value(e.bp.Connector)) {
		return false
	}
	if isPlannedChannel(e.ap) && isPlannedChannel(e.bp) {
		return strings.Contains(strings.ToLower(str(x, "signaling_family")), "twin-port")
	}
	return str(x, "cable_topology") == "splitter" && splitterRateMatches(x, mode)
}

// A breakout assembly is bought once per parent cage. Its planned connections
// share a procurement reference, and unused branches create no connections.
func selectChannelAssemblies(pairs []pair, records []c.KickoffPlanningRecord, index *cableIndex, in c.KickoffInteractiveInput, devices map[string]device, route func(pair, string) (float32, float32, string), include func(string) bool) ([]c.KickoffPlanningRecord, int, float32, float32) {
	byKey := map[string]*c.KickoffPlanningRecord{}
	for i := range records {
		r := &records[i]
		if r.Kind == "connection" && r.Status == "assembly_required" && (include == nil || include(string(value(r.Plane)))) {
			byKey[r.RecordKey] = r
		}
	}
	if len(byKey) == 0 {
		return nil, 0, 0, 0
	}
	groups := map[string][]assemblyLink{}
	cageUse := map[string]int{}
	for _, e := range pairs {
		if isPlannedChannel(e.ap) {
			cageUse[opticPhysicalKey(e.a, e.ap)]++
		}
		if isPlannedChannel(e.bp) {
			cageUse[opticPhysicalKey(e.b, e.bp)]++
		}
		if index.pins(in, e, devices[e.a], devices[e.b]) != (opticPins{}) {
			continue
		}
		if r := byKey["40-"+plannedConnectionKey(e)]; r != nil {
			groups[assemblyAnchor(e)] = append(groups[assemblyAnchor(e)], assemblyLink{pair: e, record: r})
		}
	}
	bom := map[uuid.UUID]*c.KickoffPlanningRecord{}
	selected, meters, slack := 0, float32(0), float32(0)
	rules := newMaterialPolicy(in, index)
	for anchor, links := range groups {
		first := links[0]
		port := first.ap
		if !isPlannedChannel(port) {
			port = first.bp
		}
		if len(value(port.BreakoutModes)) != 1 {
			continue
		}
		mode := value(port.BreakoutModes)[0]
		twin := isPlannedChannel(first.ap) && isPlannedChannel(first.bp)
		if len(links) > mode.ChildCount ||
			(twin && len(links) != mode.ChildCount) ||
			(!twin && len(links) != cageUse[anchor]) {
			continue
		}
		rate := int64(mode.ChildSpeedBps)
		options := index.direct[connectorKey(value(first.ap.Connector), value(first.bp.Connector))]
		var chosen cm.CmdbModelRevision
		var chosenLength, longest float32
		var chosenPreferred bool
		for _, m := range options {
			if !rules.allows("cable", linkApplication(first.pair, devices[first.a], devices[first.b]), m) {
				continue
			}
			x := Ext(m)
			length := number(x, "length_m")
			preferred := !isManagementPlane(first.plane) && preferredCable(m, in)
			if length <= 0 || (chosenLength > 0 && ((chosenPreferred && !preferred) || (chosenPreferred == preferred && length >= chosenLength))) ||
				!channelCableFits(first.pair, m, in) {
				continue
			}
			cableA, cableB := splitterEnds(x)
			var longestBranch float32
			fits := true
			for _, member := range links {
				if connectorKey(value(member.ap.Connector), value(member.bp.Connector)) != connectorKey(cableA, cableB) ||
					int64(commonSpeed(member.ap, member.bp)) != rate || member.plane != first.plane || member.technology != first.technology {
					fits = false
					break
				}
				_, upper, basis := route(member.pair, cableMedium(str(x, "cable_construction")))
				if basis == "unknown" || upper > length {
					fits = false
					break
				}
				longestBranch = max(longestBranch, upper)
			}
			if fits {
				chosen, chosenLength, longest = m, length, longestBranch
				chosenPreferred = preferred
			}
		}
		if chosen.ModelRevisionId == uuid.Nil {
			continue
		}
		id := chosen.ModelRevisionId
		qualification := qualificationConditions(chosen)
		if bom[id] == nil {
			bom[id] = &c.KickoffPlanningRecord{RecordKey: "52-assembly-sku:" + id.String(), Kind: "bom", Label: cableRevisionLabel(chosen), ModelRevisionId: &id,
				Quantity: ptr(0), LengthM: &chosenLength, Status: "catalog_sku", QuantityBasis: ptr(c.KickoffPlanningRecordQuantityBasisCatalogSku),
				ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKind("cable"))}
			if qualification != "" {
				bom[id].Message = &qualification
			}
		}
		*bom[id].Quantity++
		meters += chosenLength
		slack += chosenLength - longest
		for _, member := range links {
			setAssemblyMember(member, anchor, chosen, chosenLength, route)
			message := fmt.Sprintf("%s · 共用组件 / Shared cable assembly", cableRevisionLabel(chosen))
			if len(links) < mode.ChildCount {
				message += fmt.Sprintf(" · 已规划 %d/%d 分支 / %d of %d branches planned", len(links), mode.ChildCount, len(links), mode.ChildCount)
			}
			if qualification != "" {
				message += " · " + qualification
			}
			member.record.Message = &message
			selected++
		}
	}
	out := make([]c.KickoffPlanningRecord, 0, len(bom))
	for _, r := range bom {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RecordKey < out[j].RecordKey })
	return out, selected, meters, slack
}

func setAssemblyMember(member assemblyLink, key string, model cm.CmdbModelRevision, length float32, route func(pair, string) (float32, float32, string)) {
	lo, hi, basis := route(member.pair, cableMedium(str(Ext(model), "cable_construction")))
	member.record.LengthMinM, member.record.LengthMaxM, member.record.LengthBasis = &lo, &hi, &basis
	member.record.Status = "assembly_sku"
	member.record.Message = ptr(cableRevisionLabel(model) + " · " + qualificationConditions(model))
	if member.record.Item != nil && member.record.Item.Attributes.Engineering != nil {
		planning := *member.record.Item.Attributes.Engineering
		planning["expected.cable_assembly.key"] = key
		planning["expected.cable_assembly.model_revision_id"] = model.ModelRevisionId.String()
		planning["expected.cable_assembly.length_mm"] = strconv.Itoa(int(math.Round(float64(length) * 1000)))
	}
	member.record.CableCandidates = ptr([]c.KickoffPlanningCableCandidate{{ModelRevisionId: model.ModelRevisionId, Label: cableRevisionLabel(model), NominalLengthM: &length}})
}

func assemblyAnchor(e pair) string {
	a, am := modeParent(e.ap)
	b, bm := modeParent(e.bp)
	switch {
	case am == "":
		return e.b + "/" + b
	case bm == "":
		return e.a + "/" + a
	default:
		x, y := e.a+"/"+a, e.b+"/"+b
		if x > y {
			x, y = y, x
		}
		return x + "|" + y
	}
}
