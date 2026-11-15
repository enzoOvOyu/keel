package planning

import (
	"fmt"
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

// Missing direct cables become explicit procurement requirements. Optic candidates
// are not chosen or installed from an electrical connector alone: cooling, branch
// mode, fiber and reach remain distinct from a device's native port capability.
func opticRequirements(pairs []pair, records []c.KickoffPlanningRecord, catalog []cm.CmdbModelRevision, kinds ModelKinds) []c.KickoffPlanningRecord {
	unmatched := map[string]bool{}
	for _, r := range records {
		if r.Kind == "connection" && r.ModelRevisionId == nil {
			unmatched[value(r.EndpointA)+"\x00"+value(r.EndpointB)] = true
		}
	}
	groups := map[string]*c.KickoffPlanningRecord{}
	for _, e := range pairs {
		if !unmatched[e.a+"/"+e.pa+"\x00"+e.b+"/"+e.pb] {
			continue
		}
		for _, connector := range []*string{e.ap.Connector, e.bp.Connector} {
			if !opticalCage(value(connector)) {
				continue
			}
			rate := commonSpeed(e.ap, e.bp)
			key := fmt.Sprintf("%s|%s|%s|%d", e.plane, e.technology, value(connector), rate)
			if groups[key] == nil {
				opts := []c.KickoffPlanningCableCandidate{}
				seen := map[uuid.UUID]bool{}
				for _, m := range catalog {
					x := Ext(m)
					if seen[m.ModelRevisionId] || modelKind(m, kinds) != "optic" || !strings.EqualFold(str(x, "electrical_connector"), value(connector)) || int64Number(x, "aggregate_speed_bps") != int64(rate) || !supportsProtocol(m, e.technology) {
						continue
					}
					if number(x, "optical_port_count") > 1 && (number(x, "per_optical_port_speed_bps") == 0 || number(x, "per_optical_port_speed_bps") < float32(rate)) {
						continue
					}
					seen[m.ModelRevisionId] = true
					opts = append(opts, c.KickoffPlanningCableCandidate{ModelRevisionId: m.ModelRevisionId, Label: cableLabel(catalog, m.ModelRevisionId), ConnectorA: ptr(str(x, "electrical_connector")), ConnectorB: ptr(str(x, "optical_connector")), AggregateSpeedBps: ptr(int64(rate))})
				}
				groups[key] = &c.KickoffPlanningRecord{RecordKey: "51-optic:" + key, Kind: "bom", Label: value(connector), Plane: ptr(e.plane), Technology: ptr(e.technology), ConnectorA: connector, TargetSpeedBps: ptr(int64(rate)), Quantity: ptr(0), QuantityBasis: ptr(c.KickoffPlanningRecordQuantityBasisConnectionRequirement), ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKind("optic_requirement")), Status: "optic_qualification_required", CableCandidates: &opts, Message: ptr("可插拔光连接方案的端点需求；需核对模块壳体/模式、光纤和距离，非已选实物数量 / Optical option endpoint demand, not selected hardware")}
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

func cableMedium(construction string) string {
	v := strings.ToLower(construction)
	if strings.Contains(v, "copper") || strings.Contains(v, "utp") || strings.Contains(v, "dac") {
		return "copper"
	}
	if strings.Contains(v, "fiber") || strings.Contains(v, "fibre") || strings.Contains(v, "optical") {
		return "fiber"
	}
	return ""
}
func mediumGraph(in c.KickoffInteractiveInput, medium string) map[string][]pathEdge {
	graph := map[string][]pathEdge{}
	for _, e := range value(in.PathSegments) {
		allowed := len(value(e.Media)) == 0
		for _, m := range value(e.Media) {
			if strings.EqualFold(m, medium) || medium == "fiber" && (strings.EqualFold(m, "optical") || strings.EqualFold(m, "fibre")) {
				allowed = true
			}
		}
		if !allowed {
			continue
		}
		graph[e.FromNode] = append(graph[e.FromNode], pathEdge{e.ToNode, e.LengthM, nil})
		graph[e.ToNode] = append(graph[e.ToNode], pathEdge{e.FromNode, e.LengthM, nil})
	}
	return graph
}
