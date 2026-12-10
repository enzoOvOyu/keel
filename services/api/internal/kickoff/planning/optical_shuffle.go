package planning

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

type passiveSpan struct {
	application string
	assemblyKey string
	model       cm.CmdbModelRevision
	optics      [2]opticalEnd
	connectors  [2]string
	path        cm.CmdbPlannedOpticalPathSegment
}

type opticalEnd struct {
	device    string
	port      cm.CmdbPortTemplate
	cage      string
	connector string
	fiberMode string
	lane      int
	optic     cm.CmdbModelRevision
}

func opticalRouteReference(route c.KickoffOpticalShuffleRoute) string {
	if ref := strings.TrimSpace(value(route.SourceRef)); ref != "" {
		return ref + " — "
	}
	return ""
}

func opticalLinkEnd(device string, port cm.CmdbPortTemplate) opticalEnd {
	// The existing breakout representation retains the parent and the actual
	// selected logical channel. Native optical ports carry one channel.
	parent, suffix, split := strings.Cut(port.TemplatePath, planningModePath)
	lane := 1
	if split {
		_, text, _ := strings.Cut(suffix, "/")
		lane, _ = strconv.Atoi(text)
	} else if cage, channel, native := strings.Cut(port.TemplatePath, rubinNativeChannelPath); native {
		parent = cage
		lane, _ = strconv.Atoi(channel)
	}
	return opticalEnd{device: device, port: port, cage: device + "/" + parent, connector: value(port.Connector), lane: lane}
}

func panelEnd(device string, port cm.CmdbPortTemplate, channel cm.CmdbOpticalShuffleChannel, rate int) opticalEnd {
	cage := device + "/" + port.TemplatePath
	port.Name += "[optical-passive:" + strconv.Itoa(channel.Channel) + "]"
	port.TemplatePath += planningModePath + url.PathEscape("optical-passive") + "/" + strconv.Itoa(channel.Channel)
	port.SupportedSpeedBps = []int{rate}
	port.BreakoutModes = nil
	return opticalEnd{device: device, port: port, cage: cage, connector: value(port.Connector), lane: channel.Channel}
}

// Resolve only explicitly assigned paths. Switches are never traversed as
// passive devices. Each generated segment is physical; the original pairing
// remains the input to end-to-end capacity and reachability calculations.
func routeOpticalShuffle(in c.KickoffInteractiveInput, ds []device, links []pair, index *cableIndex) ([]pair, error) {
	if in.SiteConstraints == nil || len(value(in.SiteConstraints.OpticalShuffleRoutes)) == 0 {
		return links, nil
	}
	type pairKey struct{ a, ap, b, bp string }
	routes := map[pairKey]c.KickoffOpticalShuffleRoute{}
	for _, route := range value(in.SiteConstraints.OpticalShuffleRoutes) {
		key := pairKey{route.SourceDevice, route.SourcePort, route.DestinationDevice, route.DestinationPort}
		if _, exists := routes[key]; exists || len(route.Panels) == 0 && route.PlannedCompute == nil || len(route.Panels) > 4 || len(route.CableModelRevisionIds) != len(route.Panels)+1 {
			return nil, fmt.Errorf("invalid or duplicate optical shuffle route for %s/%s", key.a, key.ap)
		}
		routes[key] = route
	}
	devices := make(map[string]device, len(ds))
	for _, d := range ds {
		devices[d.key] = d
	}
	type layout struct {
		ports map[string]cm.CmdbPortTemplate
		peers map[cm.CmdbOpticalShuffleChannel]cm.CmdbOpticalShuffleChannel
		rate  int64
	}
	layouts := map[uuid.UUID]layout{}
	cableByCages := map[string]uuid.UUID{}
	opticByCage := map[string]uuid.UUID{}
	peerCages := map[string]string{}
	used := map[string]bool{}
	out := make([]pair, 0, len(links)+len(routes))
	for _, link := range links {
		key := pairKey{link.a, link.pa, link.b, link.pb}
		route, exists := routes[key]
		if !exists {
			for _, ports := range [][2]string{{link.ap.TemplatePath, link.bp.TemplatePath}, {link.pa, link.bp.TemplatePath}, {link.ap.TemplatePath, link.pb}} {
				candidate := pairKey{link.a, ports[0], link.b, ports[1]}
				if r, ok := routes[candidate]; ok && r.PlannedCompute != nil {
					key, route, exists = candidate, r, true
					break
				}
			}
		}
		if !exists {
			out = append(out, link)
			continue
		}
		delete(routes, key)
		location := opticalRouteReference(route)
		rate := pairRate(link)
		if rate <= 0 {
			return nil, fmt.Errorf("optical shuffle link %s/%s has no line rate", key.a, key.ap)
		}
		start := opticalLinkEnd(link.a, link.ap)
		end := opticalLinkEnd(link.b, link.bp)
		for _, side := range []struct {
			end        *opticalEnd
			attachment *c.KickoffOpticalShuffleOptic
		}{{&start, route.SourceOptic}, {&end, route.DestinationOptic}} {
			if side.attachment == nil {
				continue
			}
			optic := index.models[side.attachment.ModelRevisionId]
			if err := attachShuffleOptic(side.end, devices[side.end.device], *side.attachment, optic, index, link.technology, rate); err != nil {
				return nil, err
			}
			parent := opticPhysicalKey(side.end.device, side.end.port)
			if previous, exists := opticByCage[parent]; exists && previous != optic.ModelRevisionId {
				return nil, fmt.Errorf("optical cage %s selects two different modules", parent)
			}
			opticByCage[parent] = optic.ModelRevisionId
		}
		if start.optic.ModelRevisionId != uuid.Nil && end.optic.ModelRevisionId != uuid.Nil &&
			number(Ext(start.optic), "wavelength_nm") != number(Ext(end.optic), "wavelength_nm") {
			return nil, fmt.Errorf("optical path %s/%s selects modules with different wavelengths", key.a, key.ap)
		}
		var standardLength float32
		for _, id := range route.CableModelRevisionIds {
			standardLength += number(Ext(index.models[id]), "length_m")
		}
		for _, endpoint := range []opticalEnd{start, end} {
			if endpoint.optic.ModelRevisionId == uuid.Nil {
				continue
			}
			for _, cable := range route.CableModelRevisionIds {
				if standardLength > opticReach(endpoint.optic, index.models[cable]) {
					return nil, fmt.Errorf("optical path %s/%s exceeds the selected module's published reach for the fiber grade", key.a, key.ap)
				}
			}
		}
		var spans [][2]opticalEnd
		for _, hop := range route.Panels {
			d := devices[hop.DeviceKey]
			profile := d.model.Specification.OpticalShuffle
			group := value(d.groupInput.NetworkGroup)
			if d.kind != "patch_panel" || profile == nil || group != "" && group != link.group {
				return nil, fmt.Errorf("%s needs a published optical shuffle model compatible with network group %q", hop.DeviceKey, link.group)
			}
			spec, ok := layouts[d.model.ModelRevisionId]
			if !ok {
				spec = layout{ports: map[string]cm.CmdbPortTemplate{}, peers: map[cm.CmdbOpticalShuffleChannel]cm.CmdbOpticalShuffleChannel{}, rate: profile.LineRateBps}
				for _, port := range value(d.model.PortTemplates) {
					spec.ports[port.TemplatePath] = port
				}
				for _, edge := range profile.Mappings {
					spec.peers[edge.Ingress] = edge.Egress
					spec.peers[edge.Egress] = edge.Ingress
				}
				layouts[d.model.ModelRevisionId] = spec
			}
			inputChannel := cm.CmdbOpticalShuffleChannel(hop.Ingress)
			peer, ok := spec.peers[inputChannel]
			if !ok || int64(rate) != spec.rate {
				return nil, fmt.Errorf("%s%s/%s channel %d has no published shuffle path at %d bps", location, d.key, hop.Ingress.PortTemplatePath, hop.Ingress.Channel, rate)
			}
			if hop.Egress != nil && peer != cm.CmdbOpticalShuffleChannel(*hop.Egress) {
				return nil, fmt.Errorf("%s%s/%s channel %d: schedule output disagrees with published panel channel mapping", location, d.key, hop.Ingress.PortTemplatePath, hop.Ingress.Channel)
			}
			ingress := panelEnd(d.key, spec.ports[inputChannel.PortTemplatePath], inputChannel, rate)
			egress := panelEnd(d.key, spec.ports[peer.PortTemplatePath], peer, rate)
			ingress.fiberMode = str(Ext(d.model), "fiber_mode")
			egress.fiberMode = ingress.fiberMode
			spans = append(spans, [2]opticalEnd{start, ingress})
			start = egress
		}
		spans = append(spans, [2]opticalEnd{start, end})
		for ordinal, span := range spans {
			a, b := span[0], span[1]
			id := route.CableModelRevisionIds[ordinal]
			model, ok := index.models[id]
			if !ok || !shuffleCableFits(a, b, model, link.technology, rate) {
				return nil, fmt.Errorf("%soptical span %s to %s: cable %s does not match the connectors, fiber mode, line rate or channel positions", location, a.cage, b.cage, id)
			}
			if a.cage == b.cage || peerCages[a.cage] != "" && peerCages[a.cage] != b.cage || peerCages[b.cage] != "" && peerCages[b.cage] != a.cage {
				return nil, fmt.Errorf("point-to-point optical connector %s or %s has more than one physical peer", a.cage, b.cage)
			}
			for _, ep := range []opticalEnd{a, b} {
				lane := ep.cage + "#" + strconv.Itoa(ep.lane)
				if used[lane] {
					return nil, fmt.Errorf("optical channel %s is used by more than one link", lane)
				}
				used[lane] = true
			}
			peerCages[a.cage], peerCages[b.cage] = b.cage, a.cage
			first, second := a.cage, b.cage
			if first > second {
				first, second = second, first
			}
			assembly := plannedConnectionKey(pair{plane: "optical-span", a: first, b: second})
			if prior, exists := cableByCages[assembly]; exists && prior != id {
				return nil, fmt.Errorf("optical span %s to %s selects different catalog cables for the same physical assembly", a.cage, b.cage)
			}
			cableByCages[assembly] = id
			segment := link
			segment.referenceOnly = false
			segment.a, segment.ap, segment.pa = a.device, a.port, a.port.Name
			segment.b, segment.bp, segment.pb = b.device, b.port, b.port.Name
			segment.linkRateBPS = rate
			segment.passive = &passiveSpan{
				application: linkApplication(link, devices[link.a], devices[link.b]), assemblyKey: assembly, model: model, optics: span, connectors: [2]string{a.connector, b.connector},
				path: cm.CmdbPlannedOpticalPathSegment{
					PathKey: plannedConnectionKey(link), Ordinal: ordinal + 1, SegmentCount: len(spans),
				}}
			out = append(out, segment)
		}
	}
	if len(routes) > 0 {
		for key := range routes {
			return nil, fmt.Errorf("optical shuffle route %s/%s to %s/%s does not match a solved link", key.a, key.ap, key.b, key.bp)
		}
	}
	return out, nil
}

func shuffleCableFits(a, b opticalEnd, cable cm.CmdbModelRevision, technology string, rate int) bool {
	x := Ext(cable)
	left, right := splitterEnds(x)
	// Point-to-point fibers preserve the reviewed logical channel number. The
	// rearrangement is in the mapped panel; no pin assignments are inferred.
	fibers := number(x, "active_fiber_count")
	if fibers == 0 {
		fibers = number(x, "fiber_count")
	}
	channels := int(fibers) / 2
	limit := int64Number(x, "aggregate_speed_bps")
	mode := str(x, "fiber_mode")
	return left != "" && right != "" && a.lane == b.lane && a.lane > 0 && a.lane <= channels &&
		(limit == 0 || limit >= int64(rate)*int64(a.lane)) && str(x, "cable_topology") == "point_to_point" &&
		(mode == "single_mode" || mode == "multimode") &&
		(a.fiberMode == "" || a.fiberMode == mode) && (b.fiberMode == "" || b.fiberMode == mode) && str(x, "polarity") != "" &&
		connectorKey(left, right) == connectorKey(a.connector, b.connector) &&
		number(x, "length_m") > 0 && cableMedium(str(x, "cable_construction")) == "fiber" &&
		(len(anyStrings(x["protocols"])) == 0 || supportsProtocol(cable, technology))
}

func attachShuffleOptic(end *opticalEnd, device device, attachment c.KickoffOpticalShuffleOptic, optic cm.CmdbModelRevision, index *cableIndex, technology string, rate int) error {
	x := Ext(optic)
	connector, count := opticConnector(optic), int64Number(x, "optical_port_count")
	opticalRate := int64Number(x, "per_optical_port_speed_bps")
	if count == 1 && opticalRate == 0 {
		opticalRate = int64Number(x, "aggregate_speed_bps")
	}
	shell := index.endpointShell(device, end.port)
	mode := str(x, "fiber_mode")
	if optic.ModelRevisionId == uuid.Nil || attachment.ConnectorOrdinal < 1 || int64(attachment.ConnectorOrdinal) > count ||
		attachment.OpticalChannel < 1 || attachment.OpticalChannel > 64 ||
		opticalRate < int64(attachment.OpticalChannel)*int64(rate) ||
		(mode != "single_mode" && mode != "multimode") || opticReach(optic, cm.CmdbModelRevision{}) <= 0 || number(x, "wavelength_nm") <= 0 ||
		connector == "" || !strings.EqualFold(str(x, "electrical_connector"), end.connector) ||
		(shell != "" && str(x, "cooling_shell") != shell) || !supportsProtocol(optic, technology) {
		return fmt.Errorf("module %s is incompatible with the selected optical attachment at %s/%s", attachment.ModelRevisionId, end.device, end.port.Name)
	}
	end.cage += "/optic-" + strconv.Itoa(attachment.ConnectorOrdinal)
	end.lane, end.optic, end.connector = attachment.OpticalChannel, optic, connector
	end.fiberMode = mode
	return nil
}
