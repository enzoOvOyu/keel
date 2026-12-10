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

const b300ShufflePanel = "FEN-1US2MPO32x8M2"

type b300MPO struct {
	cage         string
	socket, lane int
}

func b300OpticalSocket(device string, port cm.CmdbPortTemplate, rate int) b300MPO {
	end := opticalLinkEnd(device, port)
	channels := 400 * bitsPerGb / rate
	return b300MPO{cage: end.cage, socket: (end.lane-1)/channels + 1, lane: (end.lane-1)%channels + 1}
}

type b300OpticalCircuit struct {
	link pair
	a, b b300MPO
}

type b300ShuffleBlock struct {
	inputs  [2]b300MPO
	outputs [2]b300MPO
	links   []b300OpticalCircuit
}

// A Type 2 block transposes the two channels of two source MPOs into
// two destination MPOs. Neither cage may be assigned to another block.
func b300ShuffleBlocks(circuits []b300OpticalCircuit) ([]b300ShuffleBlock, error) {
	byInput, byOutput := map[b300MPO][]int{}, map[b300MPO][]int{}
	mpos := make([][2]b300MPO, len(circuits))
	for i, c := range circuits {
		a, b := c.a, c.b
		a.lane, b.lane = 0, 0
		mpos[i] = [2]b300MPO{a, b}
		byInput[a] = append(byInput[a], i)
		byOutput[b] = append(byOutput[b], i)
	}
	seen := make([]bool, len(circuits))
	var blocks []b300ShuffleBlock
	for i := range circuits {
		if seen[i] {
			continue
		}
		queue := []int{i}
		seen[i] = true
		block := b300ShuffleBlock{}
		for cursor := 0; cursor < len(queue); cursor++ {
			j := queue[cursor]
			circuit := circuits[j]
			a, b := mpos[j][0], mpos[j][1]
			input, output := circuit.b.lane-1, circuit.a.lane-1
			if block.inputs[input] != (b300MPO{}) && block.inputs[input] != a ||
				block.outputs[output] != (b300MPO{}) && block.outputs[output] != b {
				return nil, fmt.Errorf("%s and %s do not fit the published 2×2 MPO mapping", circuit.link.a, circuit.link.b)
			}
			block.inputs[input], block.outputs[output] = a, b
			block.links = append(block.links, circuit)
			for _, neighbors := range [][]int{byInput[a], byOutput[b]} {
				for _, k := range neighbors {
					if !seen[k] {
						seen[k] = true
						queue = append(queue, k)
					}
				}
			}
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}

func b300PublishedPart(models map[uuid.UUID]cm.CmdbModelRevision, part string) cm.CmdbModelRevision {
	for _, id := range slices.SortedFunc(maps.Keys(models), func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) }) {
		model := models[id]
		if str(Ext(model), "manufacturer_part_number") == part {
			return model
		}
	}
	return cm.CmdbModelRevision{}
}

type b300OpticalMaterials struct {
	host, network cm.CmdbModelRevision
	cables        []cm.CmdbModelRevision
}

func (m b300OpticalMaterials) attachments(circuit b300OpticalCircuit, devices map[string]device, in c.KickoffInteractiveInput, index *cableIndex, rules materialPolicy) (*c.KickoffOpticalShuffleOptic, *c.KickoffOpticalShuffleOptic) {
	a, b := devices[circuit.link.a], devices[circuit.link.b]
	am, bm := m.network, m.network
	if a.kind != "switch" {
		am = m.host
	}
	pins := index.pins(in, circuit.link, a, b)
	use := linkApplication(circuit.link, a, b)
	resolve := func(d device, port cm.CmdbPortTemplate, socket b300MPO, standard cm.CmdbModelRevision, pin uuid.UUID) *c.KickoffOpticalShuffleOptic {
		if pin == uuid.Nil && len(rules.stock["optic"]) == 0 {
			return &c.KickoffOpticalShuffleOptic{ModelRevisionId: standard.ModelRevisionId, ConnectorOrdinal: socket.socket, OpticalChannel: socket.lane}
		}
		choices := []cm.CmdbModelRevision{standard}
		if pin != uuid.Nil {
			choices = []cm.CmdbModelRevision{index.models[pin]}
		} else if len(rules.stock["optic"]) > 0 {
			choices = index.optics[strings.ToUpper(value(port.Connector))]
		}
		for _, m := range choices {
			if !rules.opticAllowed(use, d, m) {
				continue
			}
			x := Ext(m)
			if opticConnector(m) != "MPO-12/APC" || str(x, "fiber_mode") != "single_mode" || str(x, "cooling_shell") != str(Ext(standard), "cooling_shell") || number(x, "wavelength_nm") != number(Ext(standard), "wavelength_nm") {
				continue
			}
			attach := c.KickoffOpticalShuffleOptic{ModelRevisionId: m.ModelRevisionId, ConnectorOrdinal: socket.socket, OpticalChannel: socket.lane}
			end := opticalLinkEnd(d.key, port)
			if attachShuffleOptic(&end, d, attach, m, index, circuit.link.technology, pairRate(circuit.link)) == nil {
				return &attach
			}
		}
		return nil
	}
	return resolve(a, circuit.link.ap, circuit.a, am, pins.a), resolve(b, circuit.link.bp, circuit.b, bm, pins.b)
}

func b300PanelPlacement(panel device, near string, racks []*rack, policy c.KickoffPlanningPolicy) device {
	var available *rack
	for _, r := range racks {
		if r.input.ResourceKey == near {
			available = r
			break
		}
	}
	if available != nil {
		if u, _ := feasible(available, panel, policy); u > 0 {
			panel.rack, panel.start = available.input.ResourceKey, u
			occupy(available, panel)
			return panel
		}
	}
	for _, r := range racks {
		if available != nil && (value(r.input.Site) != value(available.input.Site) || value(r.input.Room) != value(available.input.Room)) {
			continue
		}
		if u, _ := feasible(r, panel, policy); u > 0 {
			panel.rack, panel.start = r.input.ResourceKey, u
			occupy(r, panel)
			break
		}
	}
	return panel
}

func planB300OpticalRoutes(in c.KickoffInteractiveInput, ds []device, rs []*rack, pairs []pair, models map[uuid.UUID]cm.CmdbModelRevision, index *cableIndex, policy c.KickoffPlanningPolicy) (c.KickoffInteractiveInput, []device, []c.KickoffPlanningIssue) {
	site := value(in.SiteConstraints)
	reqs := networkRequirements(in.SiteConstraints)
	devices := make(map[string]device, len(ds))
	for _, d := range ds {
		devices[d.key] = d
	}
	explicitGroups := map[string]bool{}
	for _, route := range value(site.OpticalShuffleRoutes) {
		explicitGroups[value(devices[route.SourceDevice].groupInput.NetworkGroup)] = true
	}
	var direct []b300OpticalCircuit
	shuffled := map[string][]b300OpticalCircuit{}
	for _, link := range pairs {
		ref := value(reqs[networkRequirementKey{link.group, "compute"}].ComputeReference)
		if !link.nodeFabric || !link.referenceOnly || explicitGroups[link.group] || ref != hgxNcpReference {
			continue
		}
		rate := pairRate(link)
		circuit := b300OpticalCircuit{link: link, a: b300OpticalSocket(link.a, link.ap, rate), b: b300OpticalSocket(link.b, link.bp, rate)}
		if link.shuffle {
			shuffled[link.group] = append(shuffled[link.group], circuit)
		} else {
			direct = append(direct, circuit)
		}
	}
	if len(direct)+len(shuffled) == 0 {
		return in, ds, nil
	}
	if method := value(in.CablingMethod); method == "aoc" || method == "dac" {
		return in, ds, []c.KickoffPlanningIssue{issue("cable", "B300_OPTICAL_METHOD_CONFLICT", "B300",
			"本 B300 配线方案使用可插拔光模块和 MPO 光纤，请调整线缆介质后重新生成", len(direct))}
	}
	panelModel := b300PublishedPart(models, b300ShufflePanel)
	materials := b300OpticalMaterials{host: b300PublishedPart(index.models, "980-9I301-00NM00"),
		network: b300PublishedPart(index.models, "980-9I30G-F4NM00")}
	for _, cable := range index.fibers {
		if str(Ext(cable), "fiber_mode") != "single_mode" || !permittedCable(cable, in) {
			continue
		}
		end := opticalEnd{connector: "MPO-12/APC", lane: 2, fiberMode: "single_mode"}
		if shuffleCableFits(end, end, cable, "ethernet", 200*bitsPerGb) {
			materials.cables = append(materials.cables, cable)
		}
	}
	slices.SortFunc(materials.cables, func(a, b cm.CmdbModelRevision) int {
		length := number(Ext(a), "length_m") - number(Ext(b), "length_m")
		if length != 0 {
			if length < 0 {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ModelRevisionId.String(), b.ModelRevisionId.String())
	})
	if materials.host.ModelRevisionId == uuid.Nil || materials.network.ModelRevisionId == uuid.Nil || len(materials.cables) == 0 {
		return in, ds, []c.KickoffPlanningIssue{issue("cable", "B300_OPTICAL_MATERIAL_REQUIRED", "B300", "缺少 B300 主机平顶／交换机鳍片 DR4 光模块或单模 MPO/APC 跳线修订", 1)}
	}

	rackIndex := make(map[string]*rack, len(rs))
	for _, r := range rs {
		rackIndex[r.input.ResourceKey] = r
	}
	graph, cache := mediumGraph(in, "fiber"), map[string]map[string]float32{}
	rules := newMaterialPolicy(in, index)
	spans := map[b300MPO]cm.CmdbModelRevision{}
	reserved := map[uuid.UUID]int{}
	selectSpan := func(key b300MPO, a, b device, use string) cm.CmdbModelRevision {
		if m, ok := spans[key]; ok {
			return m
		}
		_, upper, basis := cableRouteRange(a, b, rackIndex[a.rack], rackIndex[b.rack], graph, cache, policy)
		var first cm.CmdbModelRevision
		if basis == "unknown" {
			return first
		}
		for _, m := range materials.cables {
			if !rules.allows("cable", use, m) || number(Ext(m), "length_m") < upper+policy.ServiceSlackM {
				continue
			}
			if first.ModelRevisionId == uuid.Nil {
				first = m
			}
			demand, limited := rules.stock["cable"][m.ModelRevisionId]
			if !limited || reserved[m.ModelRevisionId] < demand.Quantity {
				return m
			}
		}
		return first
	}
	var findings []c.KickoffPlanningIssue
	routes := slices.Clone(value(site.OpticalShuffleRoutes))
	missing := map[string]int{}
	emit := func(circuit b300OpticalCircuit, panel *device, block int) {
		link := circuit.link
		aOptic, bOptic := materials.attachments(circuit, devices, in, index, rules)
		a, b := devices[link.a], devices[link.b]
		use := linkApplication(link, a, b)
		if aOptic == nil || bOptic == nil || a.rack == "" || b.rack == "" {
			missing[link.group]++
			return
		}
		route := c.KickoffOpticalShuffleRoute{SourceDevice: link.a, SourcePort: link.pa,
			DestinationDevice: link.b, DestinationPort: link.pb, SourceOptic: aOptic, DestinationOptic: bOptic}
		route.PlannedCompute = &struct {
			LineRateBps int64   `json:"line_rate_bps"`
			Plane       string  `json:"plane"`
			Rail        *string `json:"rail,omitempty"`
		}{Plane: link.planningPlane, LineRateBps: int64(pairRate(link))}
		segments := [][2]device{{a, b}}
		if panel != nil {
			route.Panels = []c.KickoffOpticalShuffleHop{{DeviceKey: panel.key, Ingress: c.CmdbOpticalShuffleChannel{
				PortTemplatePath: fmt.Sprintf("group/%d/in/%d", block, circuit.b.lane), Channel: circuit.a.lane}}}
			segments = [][2]device{{a, *panel}, {*panel, b}}
		}
		var total float32
		keys := [2]b300MPO{circuit.a, circuit.b}
		keys[0].lane, keys[1].lane = 0, 0
		for ordinal, segment := range segments {
			selected := selectSpan(keys[ordinal], segment[0], segment[1], use)
			if selected.ModelRevisionId == uuid.Nil || !opticalMethodFits(link, selected, in) {
				missing[link.group]++
				return
			}
			total += number(Ext(selected), "length_m")
			if total > min(opticReach(index.models[aOptic.ModelRevisionId], selected), opticReach(index.models[bOptic.ModelRevisionId], selected)) {
				missing[link.group]++
				return
			}
			route.CableModelRevisionIds = append(route.CableModelRevisionIds, selected.ModelRevisionId)
		}
		for i, id := range route.CableModelRevisionIds {
			if _, exists := spans[keys[i]]; !exists {
				spans[keys[i]] = index.models[id]
				reserved[id]++
			}
		}
		routes = append(routes, route)
	}

	for _, group := range slices.Sorted(maps.Keys(shuffled)) {
		if panelModel.Specification.OpticalShuffle == nil || len(panelModel.Specification.OpticalShuffle.Mappings) < 4 {
			findings = append(findings, issue("model", "B300_SHUFFLE_MODEL_REQUIRED", group, "缺少已发布的 200G Type 2 Shuffle 配线面板", 1))
			continue
		}
		blocks, err := b300ShuffleBlocks(shuffled[group])
		if err != nil {
			findings = append(findings, issue("network", "B300_SHUFFLE_CHANNEL_MAPPING", group, err.Error(), 1))
			continue
		}
		slices.SortStableFunc(blocks, func(a, b b300ShuffleBlock) int {
			return strings.Compare(devices[a.links[0].link.a].rack, devices[b.links[0].link.a].rack)
		})
		capacity := len(panelModel.Specification.OpticalShuffle.Mappings) / 4
		panelGroup := "b300-shuffle-" + uuid.NewSHA1(uuid.NameSpaceOID, []byte(group)).String()
		for i := 0; i < len(blocks); {
			start := i
			near := devices[blocks[i].links[0].link.a].rack
			for i < min(start+capacity, len(blocks)) && devices[blocks[i].links[0].link.a].rack == near {
				i++
			}
			panel := device{key: panelGroup + "-" + strconv.Itoa(start+1), group: panelGroup, role: "passive_cabling",
				kind: "patch_panel", model: panelModel, height: value(panelModel.Specification.UHeight), face: "both", power: ptr(float32(0)),
				groupInput: c.KickoffInteractiveDeviceGroup{GroupKey: panelGroup, AssetType: "patch_panel", NetworkGroup: ptr(group),
					Purpose: "passive_cabling", ModelDescription: b300ShufflePanel, ModelRevisionId: &panelModel.ModelRevisionId}}
			panel = b300PanelPlacement(panel, near, rs, policy)
			ds = append(ds, panel)
			for j, block := range blocks[start:i] {
				for _, circuit := range block.links {
					emit(circuit, &panel, j+1)
				}
			}
		}
	}

	// A direct MPO can have only one physical peer. Partial estates keep
	// incompatible logical channels visible as references for correction.
	peer := map[b300MPO]b300MPO{}
	conflicts := map[b300MPO]bool{}
	for _, circuit := range direct {
		a, b := circuit.a, circuit.b
		a.lane, b.lane = 0, 0
		for _, ends := range [][2]b300MPO{{a, b}, {b, a}} {
			if prior, exists := peer[ends[0]]; exists && prior != ends[1] {
				conflicts[ends[0]] = true
			}
			peer[ends[0]] = ends[1]
		}
	}
	for _, circuit := range direct {
		a, b := circuit.a, circuit.b
		a.lane, b.lane = 0, 0
		if circuit.a.lane != circuit.b.lane || conflicts[a] || conflicts[b] {
			missing[circuit.link.group]++
			continue
		}
		emit(circuit, nil, 0)
	}
	for _, group := range slices.Sorted(maps.Keys(missing)) {
		findings = append(findings, issue("cable", "B300_OPTICAL_PATH_INCOMPLETE", group, "部分 B300 光路缺少可施工的机柜布线路径、兼容物料或 MPO 对端", missing[group]))
	}
	site.OpticalShuffleRoutes = &routes
	in.SiteConstraints = &site
	return in, ds, findings
}
