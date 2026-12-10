package planning

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

type opticalAssembly struct {
	fiber, a, b                cm.CmdbModelRevision
	reach                      float32
	knownA, knownB, fiberKnown bool
}
type cableIndex struct {
	direct         map[string][]cm.CmdbModelRevision
	fibers         []cm.CmdbModelRevision
	optics         map[string][]cm.CmdbModelRevision
	assemblies     map[string][]opticalAssembly
	shellAmbiguity map[opticPort]bool
	requirements   map[uuid.UUID]map[string]string
	models         map[uuid.UUID]cm.CmdbModelRevision
}

func connectorKey(a, b string) string {
	a, b = opticalConnector(a), opticalConnector(b)
	if a > b {
		a, b = b, a
	}
	return a + "|" + b
}

func splitterEnds(x map[string]interface{}) (string, string) {
	a, b := str(x, "connector_a"), str(x, "connector_b")
	if str(x, "cable_topology") == "splitter" {
		prefix := strconv.FormatInt(int64Number(x, "branch_count"), 10) + "x"
		end := func(raw string) string {
			return strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(raw), "×", "x"), prefix))
		}
		a, b = end(a), end(b)
	}
	return a, b
}

func splitterRateMatches(x map[string]interface{}, mode cm.CmdbBreakoutMode) bool {
	return int64Number(x, "branch_count") == int64(mode.ChildCount) &&
		int64Number(x, "branch_speed_bps") == int64(mode.ChildSpeedBps)
}

func makeCableIndex(catalog []cm.CmdbModelRevision, kinds ModelKinds) *cableIndex {
	index := &cableIndex{shellAmbiguity: map[opticPort]bool{}, direct: map[string][]cm.CmdbModelRevision{}, optics: map[string][]cm.CmdbModelRevision{}, assemblies: map[string][]opticalAssembly{}, requirements: map[uuid.UUID]map[string]string{}, models: map[uuid.UUID]cm.CmdbModelRevision{}}
	for _, m := range catalog {
		index.models[m.ModelRevisionId] = m
		x := Ext(m)
		switch modelKind(m, kinds) {
		case "cable":
			a, b := splitterEnds(x)
			key := connectorKey(a, b)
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

func directCableFits(e pair, model cm.CmdbModelRevision, in c.KickoffInteractiveInput) bool {
	x := Ext(model)
	return (isManagementPlane(e.plane) || methodAllows(model, in)) &&
		!isPlannedChannel(e.ap) && !isPlannedChannel(e.bp) && str(x, "cable_topology") != "splitter" &&
		!strings.Contains(strings.ToLower(str(x, "signaling_family")), "twin-port") &&
		supportsProtocol(model, e.technology) && number(x, "length_m") > 0 &&
		int64Number(x, "aggregate_speed_bps") >= int64(commonSpeed(e.ap, e.bp))
}

func opticalMethodFits(e pair, fiber cm.CmdbModelRevision, in c.KickoffInteractiveInput) bool {
	x := Ext(fiber)
	return isManagementPlane(e.plane) || (permittedCable(fiber, in) && (value(in.CablingMethod) != "apc" ||
		(apcConnector(str(x, "connector_a")) && apcConnector(str(x, "connector_b")))))
}
func opticChannelCount(p cm.CmdbPortTemplate) int {
	if isPlannedChannel(p) && len(value(p.BreakoutModes)) > 0 {
		return value(p.BreakoutModes)[0].ChildCount
	}
	return 1
}

// QSFP-DD 的原生 100G 模式可使用 QSFP28 插头。拆分子口不能作为独立笼口使用。
func plugOptions(p cm.CmdbPortTemplate, rate int64) []string {
	cage := strings.ToUpper(value(p.Connector))
	if cage == "QSFP-DD" && rate == 100_000_000_000 && !isPlannedChannel(p) && slices.Contains(p.SupportedSpeedBps, int(rate)) {
		return []string{cage, "QSFP28"}
	}
	return []string{cage}
}

func (index *cableIndex) directOptions(e pair) []cm.CmdbModelRevision {
	rate := int64(commonSpeed(e.ap, e.bp))
	var out []cm.CmdbModelRevision
	for i, a := range plugOptions(e.ap, rate) {
		for j, b := range plugOptions(e.bp, rate) {
			for _, m := range index.direct[connectorKey(a, b)] {
				if i+j == 0 || int64Number(Ext(m), "aggregate_speed_bps") == rate {
					out = append(out, m)
				}
			}
		}
	}
	return out
}

func (index *cableIndex) endpointOptics(p cm.CmdbPortTemplate, rate int64, technology, shell string) []cm.CmdbModelRevision {
	count := opticChannelCount(p)
	out := []cm.CmdbModelRevision{}
	for _, plug := range plugOptions(p, rate) {
		for _, m := range index.optics[plug] {
			x := Ext(m)
			opticalCount := int(int64Number(x, "optical_port_count"))
			if shell != "" && str(x, "cooling_shell") != shell {
				continue
			}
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
func (index *cableIndex) optical(e pair, endpointA, endpointB device) []opticalAssembly {
	shellA, shellB := index.endpointShell(endpointA, e.ap), index.endpointShell(endpointB, e.bp)
	rate := int64(commonSpeed(e.ap, e.bp))
	key := fmt.Sprintf("%s|%s|%d|%d|%s|%s|%s|%d", value(e.ap.Connector), value(e.bp.Connector), opticChannelCount(e.ap), opticChannelCount(e.bp), shellA, shellB, e.technology, rate)
	if options, ok := index.assemblies[key]; ok {
		return options
	}
	options := []opticalAssembly{}
	for _, a := range index.endpointOptics(e.ap, rate, e.technology, shellA) {
		ax := Ext(a)
		for _, b := range index.endpointOptics(e.bp, rate, e.technology, shellB) {
			bx := Ext(b)
			if str(ax, "fiber_mode") == "" || str(ax, "fiber_mode") != str(bx, "fiber_mode") || number(ax, "wavelength_nm") <= 0 || number(ax, "wavelength_nm") != number(bx, "wavelength_nm") {
				continue
			}
			for _, fiber := range index.fibers {
				reach := min(opticReach(a, fiber), opticReach(b, fiber))
				if reach <= 0 {
					continue
				}
				x := Ext(fiber)
				if str(x, "cable_topology") == "splitter" || str(x, "fiber_mode") != str(ax, "fiber_mode") || number(x, "length_m") <= 0 || number(x, "length_m") > reach {
					continue
				}
				if connectorKey(str(x, "connector_a"), str(x, "connector_b")) != connectorKey(opticConnector(a), opticConnector(b)) {
					continue
				}
				fits, fiberKnown := fiberFits(a, b, fiber)
				if !fits {
					continue
				}
				knownA := shellA != "" && number(ax, "reach_m") > 0 && qualificationConditions(a) == ""
				knownB := shellB != "" && number(bx, "reach_m") > 0 && qualificationConditions(b) == ""
				options = append(options, opticalAssembly{fiber: fiber, a: a, b: b, reach: reach, knownA: knownA, knownB: knownB, fiberKnown: fiberKnown})
			}
		}
	}
	sort.SliceStable(options, func(i, j int) bool {
		a, b := options[i], options[j]
		rank := func(o opticalAssembly) int {
			n := 0
			if o.knownA {
				n++
			}
			if o.knownB {
				n++
			}
			if o.fiberKnown {
				n++
			}
			return n
		}
		if rank(a) != rank(b) {
			return rank(a) > rank(b)
		}
		if a.reach != b.reach {
			return a.reach < b.reach
		}
		return a.a.ModelRevisionId.String()+a.b.ModelRevisionId.String() < b.a.ModelRevisionId.String()+b.b.ModelRevisionId.String()
	})
	index.assemblies[key] = options
	return options
}
func opticPhysicalKey(device string, p cm.CmdbPortTemplate) string {
	parent, _ := modeParent(p)
	return device + "/" + parent
}
func addOpticBOM(rows map[uuid.UUID]*opticBOM, seen map[string]uuid.UUID, physical string, m cm.CmdbModelRevision, plane string, known bool, catalog []cm.CmdbModelRevision) {
	if _, ok := seen[physical]; ok {
		return
	}
	seen[physical] = m.ModelRevisionId
	if rows[m.ModelRevisionId] == nil {
		rows[m.ModelRevisionId] = &opticBOM{model: m, label: cableLabel(catalog, m.ModelRevisionId), plane: plane, known: known}
	}
	rows[m.ModelRevisionId].known = rows[m.ModelRevisionId].known && known
	rows[m.ModelRevisionId].count++
}

type opticBOM struct {
	model        cm.CmdbModelRevision
	label, plane string
	count        int
	known        bool
}
