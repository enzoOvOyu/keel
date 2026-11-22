package kickoff

import (
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ports"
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
	signature [len(connectionDetailPaths)]string
}

var connectionDetailPaths = [...]string{
	"cable.reference", "cable.identifier", "cable.model", "cable.media", "cable.reported_type", "cable.speed",
	"cable.fiber_core_count", "cable.manufacturer", "network.plane_label", "length_mm",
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
	conflict, changed := p.Engineering[side+".identity_conflict"]
	manual := r.humanEndpoint(side)
	if !manual && (conflict == true || !changed && r.data[side+".identity_conflict"] == true) {
		return workbookEndpoint{}
	}
	port := textField(r.attrs, side+"_port")
	label := textField(r.attrs, side+"_device")
	if manual {
		label, port, _ = ports.SplitEndpoint(textField(r.attrs, side), label)
	}
	if port == "" || read(side+".interface_kind") == "logical" {
		return workbookEndpoint{}
	}
	owner := read(side + ".device_candidate_id")
	if owner == "" || manual {
		match, conflict := b.identities.namedOwner(r, side, label)
		if manual && match.candidate == "" && !conflict {
			return workbookEndpoint{owner: "label:" + engineeringName(label), port: strings.TrimSpace(port)}
		}
		owner = match.candidate
	}
	return workbookEndpoint{owner, strings.TrimSpace(read(side + ".slot")), strings.TrimSpace(port), strings.TrimSpace(read(side + ".breakout_channel"))}
}

func (r workbookRecord) humanEndpoint(side string) bool {
	return slices.ContainsFunc(r.fields, func(field map[string]any) bool {
		return field["field_path"] == side && field["resolution_rule_ref"] == "human-review-v1"
	})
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
	var signature [len(connectionDetailPaths)]string
	for i, path := range connectionDetailPaths[:len(connectionDetailPaths)-1] {
		signature[i] = r.value(path)
	}
	length := r.attrs["length_mm"]
	if length == nil {
		length = p.Attrs["length_mm"]
	}
	if length != nil {
		signature[len(signature)-1] = string(marsh(length))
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
		endpointKey := func(ep workbookEndpoint) []string { return []string{ep.owner, ep.slot, ep.port, ep.channel} }
		patches[i].Engineering["connection.pair_key"] = string(marsh([]any{link.scope.phase, link.scope.alternative, endpointKey(link.pair.a), endpointKey(link.pair.b)}))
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
		// One physical pair can be repeated in different tables with complementary
		// attributes. Only competing populated values are a conflict.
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
		preferred := func(item occurrence) bool {
			return records[item.row].humanEndpoint("endpoint_a") || records[item.row].humanEndpoint("endpoint_b")
		}
		details := primary.link.signature
		var conflict bool
		for _, item := range group[1:] {
			if count := populated(item.link); preferred(item) && !preferred(primary) || preferred(item) == preferred(primary) && count > most {
				primary, most = item, count
			}
			for i, value := range item.link.signature {
				if value != "" {
					conflict = conflict || details[i] != "" && distinctConnectionDetail(i, details[i], value)
					if details[i] == "" {
						details[i] = value
					}
				}
			}
		}
		state := ""
		if collisions[scopedPort{key.scope, key.pair.a}] || collisions[scopedPort{key.scope, key.pair.b}] {
			state = "multiple_peers"
		} else if conflict {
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
							(state == "different_cable_details" && item.row != other.row) {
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
			mergeConnectionDetails(records[item.row], item.link, &patches[primary.row], &primary.link)
		}
		patches[primary.row].Engineering["connection.repeated_sources"] = duplicates
	}
}

func distinctConnectionDetail(index int, a, b string) bool {
	switch connectionDetailPaths[index] {
	case "cable.media", "cable.speed", "network.plane_label":
		return !strings.EqualFold(a, b)
	}
	return a != b
}

func mergeConnectionDetails(source workbookRecord, sourceLink workbookConnection, patch *workbookPatch, target *workbookConnection) {
	for i, path := range connectionDetailPaths {
		value := sourceLink.signature[i]
		if value == "" || target.signature[i] != "" {
			continue
		}
		if path == "length_mm" {
			for _, field := range source.fields {
				if field["field_path"] == path && source.attrs[path] != nil {
					if patch.Attrs == nil {
						patch.Attrs = map[string]any{}
					}
					patch.Attrs[path] = source.attrs[path]
					patch.link(path, source.attrs[path], workbookDatum{value, field})
					target.signature[i] = value
					break
				}
			}
		} else if evidence := source.evidence(path); evidence != nil {
			patch.Engineering[path] = source.data[path]
			if units, _ := source.attrs["engineering_units"].(map[string]any); textField(units, path) != "" {
				if patch.Units == nil {
					patch.Units = map[string]string{}
				}
				patch.Units[path] = textField(units, path)
			}
			patch.link("engineering."+path, source.data[path], workbookDatum{value, evidence})
			target.signature[i] = value
		}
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
