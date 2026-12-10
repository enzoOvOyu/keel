package planning

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func int64Number(m map[string]interface{}, key string) int64 {
	switch n := m[key].(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case float32:
		return int64(n)
	}
	return 0
}
func supportsProtocol(m cm.CmdbModelRevision, technology string) bool {
	for _, v := range anyStrings(Ext(m)["protocols"]) {
		if strings.EqualFold(v, technology) || strings.EqualFold(v, "Ethernet") && technology == "roce" {
			return true
		}
	}
	return false
}
func opticalCage(connector string) bool {
	switch strings.ToUpper(connector) {
	case "OSFP", "QSFP112", "QSFP-DD", "QSFP56", "QSFP28", "QSFP+", "SFP28", "SFP+", "SFP":
		return true
	}
	return false
}

func apcConnector(connector string) bool {
	return strings.HasSuffix(opticalConnector(connector), "/APC")
}

// Missing direct cables become explicit procurement requirements. Optic candidates
// are not chosen or installed from an electrical connector alone: cooling, branch
// mode, fiber and reach remain distinct from a device's native port capability.
func opticRequirements(pairs []pair, records []c.KickoffPlanningRecord, index *cableIndex, devices map[string]device, in c.KickoffInteractiveInput) []c.KickoffPlanningRecord {
	unmatched := map[string]bool{}
	for _, r := range records {
		if r.Kind == "connection" && r.ModelRevisionId == nil && !hasSelectedPassiveAssembly(r) {
			unmatched[value(r.EndpointA)+"\x00"+value(r.EndpointB)] = true
		}
	}
	groups := map[string]*c.KickoffPlanningRecord{}
	physicalSeen := map[string]bool{}
	for _, e := range pairs {
		method := ""
		if !isManagementPlane(e.plane) {
			method = string(value(in.CablingMethod))
		}
		if method == "dac" || method == "aoc" {
			continue
		}
		if !unmatched[e.a+"/"+e.pa+"\x00"+e.b+"/"+e.pb] {
			continue
		}
		for side, endpoint := range []struct {
			device string
			port   cm.CmdbPortTemplate
		}{{e.a, e.ap}, {e.b, e.bp}} {
			connector := endpoint.port.Connector
			parent, modeName := modeParent(endpoint.port)
			physicalKey := endpoint.device + "/" + parent
			if physicalSeen[physicalKey] {
				continue
			}
			physicalSeen[physicalKey] = true
			modeCount, channelRate := 1, int64(pairRate(e))
			if isPlannedChannel(endpoint.port) && len(value(endpoint.port.BreakoutModes)) > 0 {
				mode := value(endpoint.port.BreakoutModes)[0]
				modeCount = mode.ChildCount
				channelRate = int64(mode.ChildSpeedBps)
			}

			if !opticalCage(value(connector)) {
				continue
			}
			rate := int64(modeCount) * channelRate
			profile := index.profile(devices[endpoint.device], endpoint.port, e)
			pin := value(in.OpticChoices)[profile.key()]
			key := fmt.Sprintf("%s|%s|%s|%d|%s|%s|%s", e.plane, e.technology, value(connector), rate, modeName, profile.shell, pin)
			use := plannedMaterialUse(e, devices[e.a], devices[e.b])
			use.InstalledSide = ptr(c.KickoffPlannedMaterialUseInstalledSide([]string{"a", "b"}[side]))
			if groups[key] == nil {
				opts := []c.KickoffPlanningCableCandidate{}
				for _, m := range index.endpointOptics(endpoint.port, channelRate, e.technology, profile.shell) {
					if (pin != uuid.Nil && pin != m.ModelRevisionId) || (method == "apc" && !apcConnector(opticConnector(m))) {
						continue
					}
					x := Ext(m)
					opts = append(opts, c.KickoffPlanningCableCandidate{ModelRevisionId: m.ModelRevisionId, Label: cableRevisionLabel(m), ConnectorA: ptr(str(x, "electrical_connector")), ConnectorB: ptr(str(x, "optical_connector")), AggregateSpeedBps: ptr(rate)})
				}
				sort.Slice(opts, func(i, j int) bool { return opts[i].ModelRevisionId.String() < opts[j].ModelRevisionId.String() })
				groups[key] = &c.KickoffPlanningRecord{RecordKey: "51-optic:" + key, MaterialUses: &[]c.KickoffPlannedMaterialUse{}, Kind: "bom", Label: value(connector), Plane: ptr(e.plane), Technology: ptr(e.technology), ConnectorA: connector, TargetSpeedBps: ptr(int64(rate)), Quantity: ptr(0), QuantityBasis: ptr(c.KickoffPlanningRecordQuantityBasisPhysicalEndpointRequirement), ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKind("optic_requirement")), Status: "optic_qualification_required", CableCandidates: &opts, Message: ptr("按唯一物理笼口计数；所选模式分别匹配聚合速率及通道速率。模块与配套光纤是组合候选，不是已安装实物 / Unique physical cages, exact channel mode; optical assembly candidates")}
			}
			if !slices.ContainsFunc(*groups[key].MaterialUses, func(u c.KickoffPlannedMaterialUse) bool {
				return u.Application == use.Application && value(u.Service) == value(use.Service) && u.EndpointARole == use.EndpointARole && u.EndpointBRole == use.EndpointBRole && value(u.InstalledSide) == value(use.InstalledSide)
			}) {
				*groups[key].MaterialUses = append(*groups[key].MaterialUses, use)
			}
			*groups[key].Quantity++
		}
	}
	out := []c.KickoffPlanningRecord{}
	for _, v := range groups {
		out = append(out, *v)
	}
	return out
}

func hasSelectedPassiveAssembly(record c.KickoffPlanningRecord) bool {
	return record.Status == "assembly_sku" && record.Item != nil &&
		value(record.Item.Attributes.Engineering)["expected.cable_assembly.route_source"] == "explicit"
}

func cableMedium(construction string) string {
	v := strings.ToLower(construction)
	if strings.Contains(v, "copper") || strings.Contains(v, "utp") || strings.Contains(v, "dac") {
		return "copper"
	}
	if strings.Contains(v, "fiber") || strings.Contains(v, "fibre") || strings.Contains(v, "optical") || v == "aoc" {
		return "fiber"
	}
	return ""
}
func mediumGraph(in c.KickoffInteractiveInput, medium string) map[string][]pathEdge {
	graph := map[string][]pathEdge{}
	for _, e := range value(in.PathSegments) {
		if !pathAllowsMedium(e, medium) {
			continue
		}
		graph[e.FromNode] = append(graph[e.FromNode], pathEdge{e.ToNode, e.LengthM, nil})
		graph[e.ToNode] = append(graph[e.ToNode], pathEdge{e.FromNode, e.LengthM, nil})
	}
	return graph
}

func pathAllowsMedium(e c.KickoffPlanningPath, medium string) bool {
	if medium == "" || len(value(e.Media)) == 0 {
		return true
	}
	for _, m := range value(e.Media) {
		if strings.EqualFold(m, medium) || medium == "fiber" && (strings.EqualFold(m, "optical") || strings.EqualFold(m, "fibre")) {
			return true
		}
	}
	return false
}

// Branch/twin cable demand is counted by physical assembly, not by the number
// of logical channels. It stays a procurement proposal, never a fake two-ended
// CMDB cable asset for a multi-ended assembly.
func channelAssemblies(pairs []pair, catalog []cm.CmdbModelRevision, kinds ModelKinds, in c.KickoffInteractiveInput) []c.KickoffPlanningRecord {
	groups := map[string]*c.KickoffPlanningRecord{}
	seen := map[string]bool{}
	for _, e := range pairs {
		if !isPlannedChannel(e.ap) && !isPlannedChannel(e.bp) {
			continue
		}
		method := string(value(in.CablingMethod))
		if !isManagementPlane(e.plane) && (method == "optical_transceiver" || method == "apc") {
			continue
		}
		parentA, modeA := modeParent(e.ap)
		parentB, modeB := modeParent(e.bp)
		anchor := e.a + "/" + parentA
		channel := e.ap
		if modeA == "" {
			anchor = e.b + "/" + parentB
			channel = e.bp
		}
		if modeA != "" && modeB != "" {
			a, b := e.a+"/"+parentA, e.b+"/"+parentB
			if a > b {
				a, b = b, a
			}
			anchor = a + "|" + b
		}
		if seen[anchor] {
			continue
		}
		seen[anchor] = true
		if len(value(channel.BreakoutModes)) == 0 {
			continue
		}
		mode := value(channel.BreakoutModes)[0]
		endpoints := connectorKey(value(e.ap.Connector), value(e.bp.Connector))
		key := fmt.Sprintf("assembly|%s|%s|%s|%dx%d", e.plane, e.technology, endpoints, mode.ChildCount, mode.ChildSpeedBps)
		if groups[key] == nil {
			opts := []c.KickoffPlanningCableCandidate{}
			for _, m := range catalog {
				x := Ext(m)
				if modelKind(m, kinds) != "cable" || !supportsProtocol(m, e.technology) || (!isManagementPlane(e.plane) && !methodAllows(m, in)) {
					continue
				}
				if str(x, "cable_topology") != "splitter" && !strings.Contains(strings.ToLower(str(x, "signaling_family")), "twin-port") {
					continue
				}
				if str(x, "cable_topology") == "splitter" && !splitterRateMatches(x, mode) {
					continue
				}
				a, b := splitterEnds(x)
				if connectorKey(a, b) != endpoints {
					continue
				}
				if int64Number(x, "aggregate_speed_bps") != int64(mode.ChildCount)*int64(mode.ChildSpeedBps) {
					continue
				}
				opts = append(opts, c.KickoffPlanningCableCandidate{ModelRevisionId: m.ModelRevisionId, Label: cableLabel(catalog, m.ModelRevisionId), AggregateSpeedBps: ptr(int64(mode.ChildCount) * int64(mode.ChildSpeedBps))})
			}
			sort.Slice(opts, func(i, j int) bool { return opts[i].ModelRevisionId.String() < opts[j].ModelRevisionId.String() })
			groups[key] = &c.KickoffPlanningRecord{RecordKey: "52-" + key, Kind: "bom", Label: mode.ModeName + " " + value(channel.Connector), Plane: ptr(e.plane), Technology: ptr(e.technology), Quantity: ptr(0), QuantityBasis: ptr(c.KickoffPlanningRecordQuantityBasisPhysicalEndpointRequirement), ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKindConnectionRequirement), Status: "assembly_qualification_required", CableCandidates: &opts, Message: ptr("按物理分支/双口组件计数；候选须匹配各分支、对端和路径长度后确认，不拆算为多根原生线缆 / Physical assembly demand; confirm branch endpoints and reach")}
		}
		*groups[key].Quantity++
	}
	out := []c.KickoffPlanningRecord{}
	for _, row := range groups {
		out = append(out, *row)
	}
	return out
}
