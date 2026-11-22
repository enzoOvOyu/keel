package kickoff

import (
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
)

type workbookEndpoint struct {
	owner, slot, port, channel string
}

type workbookConflictPort struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type workbookPair struct{ a, b workbookEndpoint }

type workbookConnectionScope struct{ phase, alternative string }

type workbookConnection struct {
	scope     workbookConnectionScope
	candidate string
	pair      workbookPair
	signature [8]string
}

func conflictEndpointLabel(record workbookRecord, patch workbookPatch, side string) string {
	var fields []string
	device := textField(patch.Attrs, side+"_device")
	if device == "" {
		device = textField(record.attrs, side+"_device")
	}
	for _, value := range []string{device, record.value(side + ".slot"), textField(record.attrs, side+"_port"), record.value(side + ".breakout_channel")} {
		if value != "" {
			fields = append(fields, value)
		}
	}
	return strings.Join(fields, " · ")
}

func (b *workbookSources) connectionEndpoint(r workbookRecord, p workbookPatch, side string) workbookEndpoint {
	read := func(key string) string {
		if v := textField(p.Engineering, key); v != "" {
			return v
		}
		return r.value(key)
	}
	if p.Engineering[side+".identity_conflict"] == true || r.data[side+".identity_conflict"] == true {
		return workbookEndpoint{}
	}
	port := textField(r.attrs, side+"_port")
	if port == "" || read(side+".interface_kind") == "logical" {
		return workbookEndpoint{}
	}
	owner := read(side + ".device_candidate_id")
	if owner == "" {
		owner = b.identities[identityKey("name", engineeringName(textField(r.attrs, side+"_device")))].candidate
	}
	return workbookEndpoint{owner, engineeringName(read(side + ".slot")), port, read(side + ".breakout_channel")}
}

func (b *workbookSources) connection(r workbookRecord, p workbookPatch) (workbookConnection, bool) {
	if r.kind != "physical_connection" || r.attrs["source_context"] == true || referenceConnectionUsage(r.value("source.connection_usage")) || textField(r.attrs, "relationship_action") == "remove" {
		return workbookConnection{}, false
	}
	a, z := b.connectionEndpoint(r, p, "endpoint_a"), b.connectionEndpoint(r, p, "endpoint_b")
	if a.owner == "" || z.owner == "" {
		return workbookConnection{}, false
	}
	if slices.Compare([]string{a.owner, a.slot, a.port, a.channel}, []string{z.owner, z.slot, z.port, z.channel}) > 0 {
		a, z = z, a
	}
	// Separate labels that describe the entire cable from labels printed at an
	// endpoint. The latter can legitimately differ in a reversed worksheet.
	signature := [8]string{
		r.value("cable.reference"), r.value("cable.identifier"), r.value("cable.model"),
		r.value("cable.media"), r.value("cable.speed"), r.value("cable.fiber_core_count"),
		r.value("network.plane_label"), "",
	}
	length := r.attrs["length_mm"]
	if length == nil {
		length = p.Attrs["length_mm"]
	}
	if length != nil {
		signature[7] = string(marsh(length))
	}
	scope := workbookConnectionScope{engineeringName(r.value("source.deployment_phase")), engineeringName(r.value("source.design_alternative"))}
	return workbookConnection{scope, r.id.String(), workbookPair{a, z}, signature}, true
}

func reconcileWorkbookConnections(records []workbookRecord, patches []workbookPatch, sources map[uuid.UUID]*workbookSources) {
	type scopedPair struct {
		scope workbookConnectionScope
		pair  workbookPair
	}
	type scopedPort struct {
		scope    workbookConnectionScope
		endpoint workbookEndpoint
	}
	type occurrence struct {
		row  int
		link workbookConnection
	}
	groups := map[scopedPair][]occurrence{}
	peers := map[scopedPort]workbookEndpoint{}
	portPairs := map[scopedPort][]scopedPair{}
	collisions := map[scopedPort]bool{}
	for i, record := range records {
		link, ok := sources[record.document].connection(record, patches[i])
		if !ok {
			continue
		}
		if link.pair.a == link.pair.b {
			patches[i].Engineering["connection.validation"] = "same_endpoint"
			continue
		}
		key := scopedPair{link.scope, link.pair}
		if len(groups[key]) == 0 {
			for _, endpoint := range []workbookEndpoint{key.pair.a, key.pair.b} {
				port := scopedPort{key.scope, endpoint}
				portPairs[port] = append(portPairs[port], key)
			}
		}
		groups[key] = append(groups[key], occurrence{i, link})
		for _, side := range [][2]workbookEndpoint{{link.pair.a, link.pair.b}, {link.pair.b, link.pair.a}} {
			port := scopedPort{link.scope, side[0]}
			if prior, found := peers[port]; found && prior != side[1] {
				collisions[port] = true
			}
			peers[port] = side[1]
		}
	}
	for key, group := range groups {
		// Prefer a source record that contains every explicit detail. Missing
		// values in a second copy do not turn one cable into a conflict.
		primary := group[0]
		populated := func(link workbookConnection) int {
			count := 0
			for _, value := range link.signature {
				if value != "" {
					count++
				}
			}
			return count
		}
		most := populated(primary.link)
		for _, item := range group[1:] {
			if count := populated(item.link); count > most {
				primary, most = item, count
			}
		}
		subsumed := func(link workbookConnection) bool {
			for i, value := range link.signature {
				if value != "" && value != primary.link.signature[i] {
					return false
				}
			}
			return true
		}
		state := ""
		if collisions[scopedPort{key.scope, key.pair.a}] || collisions[scopedPort{key.scope, key.pair.b}] {
			state = "multiple_peers"
		} else if slices.ContainsFunc(group, func(item occurrence) bool { return !subsumed(item.link) }) {
			state = "different_cable_details"
		}
		if state != "" {
			var partners []scopedPair
			if state == "multiple_peers" {
				partners = append(partners, portPairs[scopedPort{key.scope, key.pair.a}]...)
				partners = append(partners, portPairs[scopedPort{key.scope, key.pair.b}]...)
			} else {
				partners = []scopedPair{key}
			}
			for _, item := range group {
				refs := []string{}
				for _, partner := range partners {
					for _, other := range groups[partner] {
						if (state == "multiple_peers" && partner != key) ||
							(state == "different_cable_details" && item.link.signature != other.link.signature) {
							refs = append(refs, other.link.candidate)
						}
					}
				}
				slices.Sort(refs)
				patches[item.row].Engineering["connection.validation"] = state
				patches[item.row].Engineering["connection.conflict_members"] = slices.Compact(refs)
				if state == "multiple_peers" {
					r, p := records[item.row], patches[item.row]
					var ports []workbookConflictPort
					for _, side := range sourceConnectionSides {
						endpoint := sources[r.document].connectionEndpoint(r, p, side)
						if collisions[scopedPort{key.scope, endpoint}] {
							ports = append(ports, workbookConflictPort{
								Key:  string(marsh([]string{endpoint.owner, endpoint.slot, endpoint.port, endpoint.channel})),
								Name: conflictEndpointLabel(r, p, side),
							})
						}
					}
					sort.Slice(ports, func(i, j int) bool { return ports[i].Key < ports[j].Key })
					labels := make([]string, len(ports))
					for i, port := range ports {
						labels[i] = port.Name
					}
					patches[item.row].Engineering["connection.conflict_ports"] = ports
					patches[item.row].Engineering["connection.conflict_subject"] = strings.Join(labels, " ↔ ")
				}
			}
			continue
		}
		if len(group) < 2 {
			continue
		}
		duplicates := make([]string, 0, len(group)-1)
		for _, item := range group {
			if item.row == primary.row {
				continue
			}
			patches[item.row].Engineering["connection.duplicate_of"] = primary.link.candidate
			duplicates = append(duplicates, item.link.candidate)
		}
		patches[primary.row].Engineering["connection.repeated_sources"] = duplicates
	}
}

func workbookConnectionIssue(v reviewCandidate, active map[uuid.UUID]bool) (string, string) {
	a := attributes(v)
	data, _ := a["engineering"].(map[string]any)
	edited := map[string]bool{}
	fields, _ := v.Content["field_evidence"].([]any)
	for _, raw := range fields {
		field, _ := raw.(map[string]any)
		if field["resolution_rule_ref"] == "human-review-v1" {
			edited[textField(field, "field_path")] = true
		}
	}
	for _, side := range []string{"endpoint_a", "endpoint_b"} {
		if data[side+".identity_conflict"] == true && !edited[side] {
			return "SOURCE_ENDPOINT_IDENTITY_CONFLICT", strings.ToUpper(strings.TrimPrefix(side, "endpoint_")) + " side: the explicit identifiers refer to different devices. Confirm the endpoint."
		}
	}
	if edited["endpoint_a"] || edited["endpoint_b"] {
		return "", "" // Re-run the CMDB domain validator using the corrected endpoints.
	}
	status := textField(data, "connection.validation")
	if status == "multiple_peers" || status == "different_cable_details" {
		if !slices.ContainsFunc(sourceConflictMembers(v), func(id uuid.UUID) bool { return active[id] }) {
			return "", ""
		}
	}
	switch status {
	case "same_endpoint":
		return "SOURCE_CONNECTION_SAME_ENDPOINT", "Both sides refer to the same device, slot and port. Confirm both endpoints."
	case "multiple_peers":
		message := "A physical port appears with more than one peer. Confirm both endpoints or exclude the conflicting record."
		if port := textField(data, "connection.conflict_subject"); port != "" {
			message = port + " — " + message
		}
		return "SOURCE_PORT_MULTIPLE_PEERS", message
	case "different_cable_details":
		return "SOURCE_CONNECTION_CABLE_CONFLICT", "The same physical endpoints have different cable details. Confirm the correct record."
	default:
		return "", ""
	}
}

func sourceConflictMembers(v reviewCandidate) []uuid.UUID {
	data, _ := attributes(v)["engineering"].(map[string]any)
	raw, _ := data["connection.conflict_members"].([]any)
	ids := make([]uuid.UUID, 0, len(raw))
	for _, item := range raw {
		if text, ok := item.(string); ok {
			if id, err := uuid.Parse(text); err == nil {
				ids = append(ids, id)
			}
		}
	}
	return ids
}
