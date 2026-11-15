package planning

import (
	"fmt"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"sort"
	"strings"
)

type opticalAssembly struct {
	fiber, a, b cm.CmdbModelRevision
	reach       float32
}
type cableIndex struct {
	direct     map[string][]cm.CmdbModelRevision
	fibers     []cm.CmdbModelRevision
	optics     map[string][]cm.CmdbModelRevision
	assemblies map[string][]opticalAssembly
}

func connectorKey(a, b string) string {
	a, b = strings.ToUpper(a), strings.ToUpper(b)
	if a > b {
		a, b = b, a
	}
	return a + "|" + b
}
func makeCableIndex(catalog []cm.CmdbModelRevision, kinds ModelKinds) *cableIndex {
	index := &cableIndex{direct: map[string][]cm.CmdbModelRevision{}, optics: map[string][]cm.CmdbModelRevision{}, assemblies: map[string][]opticalAssembly{}}
	for _, m := range catalog {
		x := Ext(m)
		switch modelKind(m, kinds) {
		case "cable":
			key := connectorKey(str(x, "connector_a"), str(x, "connector_b"))
			index.direct[key] = append(index.direct[key], m)
			if cableMedium(str(x, "cable_construction")) == "fiber" && str(x, "fiber_mode") != "" {
				index.fibers = append(index.fibers, m)
			}
		case "optic":
			index.optics[strings.ToUpper(str(x, "electrical_connector"))] = append(index.optics[strings.ToUpper(str(x, "electrical_connector"))], m)
		}
	}
	for key := range index.optics {
		sort.Slice(index.optics[key], func(i, j int) bool {
			return index.optics[key][i].ModelRevisionId.String() < index.optics[key][j].ModelRevisionId.String()
		})
	}
	return index
}
func (index *cableIndex) endpointOptics(p cm.CmdbPortTemplate, rate int64, technology string) []cm.CmdbModelRevision {
	count := 1
	if isPlannedChannel(p) && len(value(p.BreakoutModes)) > 0 {
		count = value(p.BreakoutModes)[0].ChildCount
	}
	out := []cm.CmdbModelRevision{}
	for _, m := range index.optics[strings.ToUpper(value(p.Connector))] {
		x := Ext(m)
		opticalCount := int(int64Number(x, "optical_port_count"))
		if !supportsProtocol(m, technology) || int64Number(x, "aggregate_speed_bps") != int64(count)*rate {
			continue
		}
		if count > 1 && (opticalCount != count || int64Number(x, "per_optical_port_speed_bps") != rate) {
			continue
		}
		if count == 1 && opticalCount > 1 && int64Number(x, "per_optical_port_speed_bps") < rate {
			continue
		}
		out = append(out, m)
	}
	return out
}
func opticConnector(m cm.CmdbModelRevision) string {
	x := Ext(m)
	connector := str(x, "optical_connector")
	count := int64Number(x, "optical_port_count")
	if count > 1 {
		connector = strings.TrimPrefix(connector, fmt.Sprintf("%dx ", count))
	}
	return connector
}

// 纤缆不具有电气协议/笼口速率；由两端真实光模块确定通道，不能按OSFP直接筛掉MPO纤缆。
func (index *cableIndex) optical(e pair) []opticalAssembly {
	_, am := modeParent(e.ap)
	_, bm := modeParent(e.bp)
	key := fmt.Sprintf("%s|%s|%s|%s|%s|%d", value(e.ap.Connector), value(e.bp.Connector), am, bm, e.technology, commonSpeed(e.ap, e.bp))
	if options, ok := index.assemblies[key]; ok {
		return options
	}
	options := []opticalAssembly{}
	for _, a := range index.endpointOptics(e.ap, int64(commonSpeed(e.ap, e.bp)), e.technology) {
		ax := Ext(a)
		for _, b := range index.endpointOptics(e.bp, int64(commonSpeed(e.ap, e.bp)), e.technology) {
			bx := Ext(b)
			if str(ax, "fiber_mode") == "" || str(ax, "fiber_mode") != str(bx, "fiber_mode") || number(ax, "wavelength_nm") <= 0 || number(ax, "wavelength_nm") != number(bx, "wavelength_nm") {
				continue
			}
			reach := min(number(ax, "reach_m"), number(bx, "reach_m"))
			if reach <= 0 {
				continue
			}
			for _, fiber := range index.fibers {
				x := Ext(fiber)
				if str(x, "cable_topology") == "splitter" || str(x, "fiber_mode") != str(ax, "fiber_mode") || number(x, "length_m") <= 0 || number(x, "length_m") > reach {
					continue
				}
				if connectorKey(str(x, "connector_a"), str(x, "connector_b")) != connectorKey(opticConnector(a), opticConnector(b)) {
					continue
				}
				options = append(options, opticalAssembly{fiber, a, b, reach})
			}
		}
	}
	index.assemblies[key] = options
	return options
}
func opticPhysicalKey(device string, p cm.CmdbPortTemplate) string {
	parent, _ := modeParent(p)
	return device + "/" + parent
}
func addOpticBOM(rows map[uuid.UUID]*opticBOM, seen map[string]uuid.UUID, physical string, m cm.CmdbModelRevision, plane string, catalog []cm.CmdbModelRevision) {
	if _, ok := seen[physical]; ok {
		return
	}
	seen[physical] = m.ModelRevisionId
	if rows[m.ModelRevisionId] == nil {
		rows[m.ModelRevisionId] = &opticBOM{model: m, label: cableLabel(catalog, m.ModelRevisionId), plane: plane}
	}
	rows[m.ModelRevisionId].count++
}

type opticBOM struct {
	model        cm.CmdbModelRevision
	label, plane string
	count        int
}
