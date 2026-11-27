package cmdb

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"
	api "keel/services/api/internal/platform/httpapi"
)

// Stable endpoint metadata comes from the exact same link source as Q3.
const bioFabricGroupsSQL = `, compact AS (
 SELECT e.*,
  CASE WHEN a_port_period_id IS NOT NULL THEN physical_port_a_id END AS pa,
  CASE WHEN b_port_period_id IS NOT NULL THEN physical_port_b_id END AS pb,
  jsonb_build_object('port',physical_port_a_id,'role',a_source_role,'kind',a_type,'rack',a_rack,'rack_label',ra.display_name)::text metadata_a,
  jsonb_build_object('port',physical_port_b_id,'role',b_source_role,'kind',b_type,'rack',b_rack,'rack_label',rb.display_name)::text metadata_b
 FROM eligible e LEFT JOIN assets ra ON ra.ci_id=e.a_rack LEFT JOIN assets rb ON rb.ci_id=e.b_rack
 WHERE $6::uuid IS NOT NULL AND $7::integer>0
), groups AS (
 SELECT cable_id cable, CASE WHEN cable_id IS NULL THEN connection_id END connection,
  min(CASE WHEN pb IS NULL OR pa<=pb THEN CASE WHEN pa IS NOT NULL THEN owner_asset_a_id END ELSE owner_asset_b_id END::text) a,
  min(CASE WHEN pa IS NOT NULL AND pb IS NOT NULL THEN CASE WHEN pa<=pb THEN owner_asset_b_id ELSE owner_asset_a_id END END::text) b,
  min(CASE WHEN pb IS NULL OR pa<=pb THEN CASE WHEN pa IS NOT NULL THEN a_name END ELSE b_name END) a_label,
  min(CASE WHEN pa IS NOT NULL AND pb IS NOT NULL THEN CASE WHEN pa<=pb THEN b_name ELSE a_name END END) b_label,
  min(CASE WHEN pb IS NULL OR pa<=pb THEN CASE WHEN pa IS NOT NULL THEN metadata_a END ELSE metadata_b END)::jsonb a_facts,
  min(CASE WHEN pa IS NOT NULL AND pb IS NOT NULL THEN CASE WHEN pa<=pb THEN metadata_b ELSE metadata_a END END)::jsonb b_facts,
  CASE WHEN count(DISTINCT coalesce(planning_plane,''))=1 THEN min(planning_plane) END plane,
  CASE WHEN count(DISTINCT coalesce(registered_network_scope,''))=1 THEN min(registered_network_scope) END network,
  CASE WHEN count(DISTINCT coalesce(technology,''))=1 THEN min(technology) END technology,
  CASE WHEN count(DISTINCT coalesce(planning_network_purpose,''))=1 THEN min(planning_network_purpose) END purpose,
  count(*) n,count(*) FILTER(WHERE integrity='complete') complete,
  count(DISTINCT (least(pa,pb),greatest(pa,pb))) FILTER(WHERE pa IS NOT NULL AND pb IS NOT NULL) pairs,
  count(DISTINCT least(pa,pb)) FILTER(WHERE (pa IS NULL)<>(pb IS NULL)) known_ports
 FROM compact GROUP BY cable_id, CASE WHEN cable_id IS NULL THEN connection_id END
) SELECT coalesce(jsonb_agg(to_jsonb(groups) ORDER BY cable,connection),'[]') FROM groups`

type bioFabricEndpoint struct {
	Port      uuid.UUID  `json:"port"`
	Role      string     `json:"role"`
	Kind      string     `json:"kind"`
	Rack      *uuid.UUID `json:"rack"`
	RackLabel *string    `json:"rack_label"`
	Access    string     `json:"-"`
}

func (e bioFabricEndpoint) isSwitch() bool { return e.Kind == "switch" || e.Kind == "switch_tray" }
func (e bioFabricEndpoint) isHost() bool {
	return slices.Contains([]string{"server", "compute_tray", "management_server", "storage"}, e.Kind)
}

type bioNetworkIdentity struct{ kind, group, rail, plane string }

var bioTokenSeparator = strings.NewReplacer("-", "_", " ", "_")

func bioSemanticToken(value string) string {
	return bioTokenSeparator.Replace(strings.ToLower(strings.TrimSpace(value)))
}

func bioNetwork(edge bioFabricGroup) bioNetworkIdentity {
	id := bioNetworkIdentity{kind: "other"}
	if edge.Plane != nil {
		id.plane = *edge.Plane
	}
	purpose := strings.TrimPrefix(edge.Network, "purpose:")
	if raw, ok := strings.CutPrefix(edge.Network, "planned:"); ok {
		var parts []string
		if json.Unmarshal([]byte(raw), &parts) == nil && len(parts) == 4 {
			id.group, id.rail = parts[1], parts[3]
			purpose = parts[2]
		}
	}
	id.kind = bioNetworkKind(purpose)
	if explicit := bioNetworkKind(edge.Purpose); explicit != "other" {
		id.kind = explicit
	}
	return id
}

func bioNetworkKind(purpose string) string {
	switch bioSemanticToken(purpose) {
	case "storage", "storage_fabric", "dedicated_storage":
		return "storage"
	case "storage_inband", "inband_storage", "storage_management":
		return "storage_shared"
	case "inband", "in_band", "management", "in_band_management", "host_management", "inband_management":
		return "inband"
	case "oob", "bmc", "out_of_band", "out_of_band_management", "role:oob":
		return "oob"
	default:
		return "other"
	}
}

func bioFabricNetworkCounts(columns []api.TopologyBioFabricColumn) []api.TopologyBioFabricCount {
	counts := map[string]int{}
	for _, column := range columns {
		key := string(*column.NetworkKind)
		if key == "other" && column.Plane != nil && (*column.Plane == "A" || *column.Plane == "B") {
			key = strings.ToLower(*column.Plane)
		}
		counts[key]++
	}
	out := []api.TopologyBioFabricCount{}
	for _, key := range []string{"a", "b", "storage", "storage_shared", "inband", "oob", "other"} {
		if n := counts[key]; n > 0 {
			out = append(out, api.TopologyBioFabricCount{Key: api.TopologyBioFabricCountKey(key), CableCount: n})
		}
	}
	return out
}

func bioComplete(edge bioFabricGroup) bool {
	return edge.Cable != nil && edge.A != nil && edge.B != nil && edge.Complete == edge.Count && edge.Pairs == 1
}

func bioHostLink(edge bioFabricGroup) (host, sw *uuid.UUID, endHost, endSwitch bioFabricEndpoint) {
	if edge.AFacts.isHost() && edge.BFacts.isSwitch() {
		return edge.A, edge.B, edge.AFacts, edge.BFacts
	}
	if edge.BFacts.isHost() && edge.AFacts.isSwitch() {
		return edge.B, edge.A, edge.BFacts, edge.AFacts
	}
	return nil, nil, bioFabricEndpoint{}, bioFabricEndpoint{}
}

func reviewBioFabricScope(groups []bioFabricGroup, lens string, rack uuid.UUID) ([]bioFabricGroup, []api.TopologyBioFabricRackReview, []api.TopologyBioFabricPlaneReview) {
	access := map[uuid.UUID]bioFabricEndpoint{}
	for i := range groups {
		edge := &groups[i]
		for _, current := range []struct {
			id  *uuid.UUID
			end bioFabricEndpoint
		}{{edge.A, edge.AFacts}, {edge.B, edge.BFacts}} {
			if current.id == nil || !current.end.isSwitch() {
				continue
			}
			role := bioSemanticToken(current.end.Role)
			if slices.Contains([]string{"tor", "tor_a", "tor_b", "top_of_rack", "tor_switch", "rack_access", "rack_access_switch"}, role) {
				current.end.Access = "declared_tor"
				access[*current.id] = current.end
			}
		}
	}
	for _, edge := range groups {
		if !bioComplete(edge) {
			continue
		}
		host, sw, h, s := bioHostLink(edge)
		if host == nil || h.Rack == nil || s.Rack == nil || *h.Rack != *s.Rack || access[*sw].Access != "" {
			continue
		}
		role := strings.FieldsFunc(strings.ToLower(s.Role), func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
		if slices.Contains(role, "leaf") && !slices.Contains(role, "spine") {
			s.Access = "rack_local_leaf"
			access[*sw] = s
		}
	}
	out := make([]bioFabricGroup, 0, len(groups))
	for _, edge := range groups {
		var a, b bioFabricEndpoint
		if edge.A != nil {
			a = access[*edge.A]
		}
		if edge.B != nil {
			b = access[*edge.B]
		}
		edge.AFacts.Access, edge.BFacts.Access = a.Access, b.Access
		net := bioNetwork(edge)
		switch lens {
		case "ab":
			if net.plane != "A" && net.plane != "B" {
				continue
			}
		case "storage":
			if net.kind != "storage" && net.kind != "storage_shared" {
				continue
			}
		case "tor":
			matches := func(e bioFabricEndpoint) bool {
				return e.Access != "" && (rack == uuid.Nil || e.Rack != nil && *e.Rack == rack)
			}
			if !matches(a) && !matches(b) {
				continue
			}
		}
		out = append(out, edge)
	}
	var racks []api.TopologyBioFabricRackReview
	var planes []api.TopologyBioFabricPlaneReview
	if lens == "tor" {
		racks = bioRackReviews(out)
		if rack != uuid.Nil {
			racks = slices.DeleteFunc(racks, func(row api.TopologyBioFabricRackReview) bool { return row.RackId != rack })
		}
	}
	if lens == "ab" {
		planes = bioPlaneReviews(out)
	}
	return out, racks, planes
}

func bioRackReviews(groups []bioFabricGroup) []api.TopologyBioFabricRackReview {
	type hostDomain struct {
		host  uuid.UUID
		group string
	}
	type rackFacts struct {
		row      api.TopologyBioFabricRackReview
		switches map[uuid.UUID]struct{}
		hosts    map[hostDomain]map[uuid.UUID]struct{}
	}
	racks := map[uuid.UUID]*rackFacts{}
	rack := func(end bioFabricEndpoint) *rackFacts {
		if end.Rack == nil || end.Access == "" {
			return nil
		}
		if racks[*end.Rack] == nil {
			label := end.Rack.String()
			if end.RackLabel != nil {
				label = *end.RackLabel
			}
			racks[*end.Rack] = &rackFacts{row: api.TopologyBioFabricRackReview{RackId: *end.Rack, Label: label},
				switches: map[uuid.UUID]struct{}{}, hosts: map[hostDomain]map[uuid.UUID]struct{}{}}
		}
		return racks[*end.Rack]
	}
	for _, edge := range groups {
		if edge.A != nil {
			if r := rack(edge.AFacts); r != nil {
				r.switches[*edge.A] = struct{}{}
			}
		}
		if edge.B != nil {
			if r := rack(edge.BFacts); r != nil {
				r.switches[*edge.B] = struct{}{}
			}
		}
		if !bioComplete(edge) {
			continue
		}
		if a, b := rack(edge.AFacts), rack(edge.BFacts); a != nil && a == b && *edge.A != *edge.B {
			a.row.InterswitchCables++
		}
		host, sw, h, s := bioHostLink(edge)
		r := rack(s)
		if host == nil || r == nil || h.Rack == nil || *h.Rack != *s.Rack {
			continue
		}
		net := bioNetwork(edge)
		// Keep unlike fabrics separate. A BMC link cannot satisfy a compute or storage dual attachment.
		group := net.group
		if group == "" {
			group = edge.Network
		}
		if group == "" || strings.HasPrefix(group, "multi-purpose:") {
			continue
		}
		k := hostDomain{*host, edge.Technology + "\x00" + net.kind + "\x00" + group}
		if r.hosts[k] == nil {
			r.hosts[k] = map[uuid.UUID]struct{}{}
		}
		r.hosts[k][*sw] = struct{}{}
	}
	out := make([]api.TopologyBioFabricRackReview, 0, len(racks))
	for _, r := range racks {
		byHost := map[uuid.UUID]int{}
		for k, sw := range r.hosts {
			byHost[k.host] = max(byHost[k.host], len(sw))
		}
		for _, count := range byHost {
			if count > 1 {
				r.row.DualAccess++
			} else {
				r.row.SingleAccess++
			}
		}
		r.row.Switches = len(r.switches)
		out = append(out, r.row)
	}
	slices.SortFunc(out, func(a, b api.TopologyBioFabricRackReview) int {
		return cmp.Or(strings.Compare(a.Label, b.Label), strings.Compare(a.RackId.String(), b.RackId.String()))
	})
	return out
}

func bioPlaneReviews(groups []bioFabricGroup) []api.TopologyBioFabricPlaneReview {
	type hostPlane struct {
		ports map[uuid.UUID]struct{}
		rails map[string]map[uuid.UUID]struct{}
	}
	type groupFacts struct {
		row      api.TopologyBioFabricPlaneReview
		hosts    map[uuid.UUID][2]*hostPlane
		switches map[uuid.UUID]uint8
	}
	fabrics := map[string]*groupFacts{}
	for _, edge := range groups {
		if !bioComplete(edge) {
			continue
		}
		net := bioNetwork(edge)
		plane := 0
		if net.plane == "B" {
			plane = 1
		} else if net.plane != "A" {
			continue
		}
		key := edge.Technology + ":" + net.group
		g := fabrics[key]
		if g == nil {
			g = &groupFacts{row: api.TopologyBioFabricPlaneReview{Key: key, Label: net.group},
				hosts: map[uuid.UUID][2]*hostPlane{}, switches: map[uuid.UUID]uint8{}}
			fabrics[key] = g
		}
		if plane == 0 {
			g.row.ACables++
		} else {
			g.row.BCables++
		}
		// Leave comparisons unknown without a recorded group identity.
		if net.group == "" {
			continue
		}
		if edge.AFacts.isSwitch() {
			g.switches[*edge.A] |= 1 << plane
		}
		if edge.BFacts.isSwitch() {
			g.switches[*edge.B] |= 1 << plane
		}
		host, _, end, _ := bioHostLink(edge)
		if host == nil {
			continue
		}
		p := g.hosts[*host]
		if p[plane] == nil {
			p[plane] = &hostPlane{ports: map[uuid.UUID]struct{}{}, rails: map[string]map[uuid.UUID]struct{}{}}
		}
		p[plane].ports[end.Port] = struct{}{}
		if net.rail != "" {
			if p[plane].rails[net.rail] == nil {
				p[plane].rails[net.rail] = map[uuid.UUID]struct{}{}
			}
			p[plane].rails[net.rail][end.Port] = struct{}{}
		}
		g.hosts[*host] = p
	}
	out := make([]api.TopologyBioFabricPlaneReview, 0, len(fabrics))
	for _, g := range fabrics {
		for _, planes := range g.hosts {
			a, b := planes[0], planes[1]
			switch {
			case a == nil:
				g.row.BOnly++
			case b == nil:
				g.row.AOnly++
			default:
				g.row.Both++
				if len(a.ports) != len(b.ports) {
					g.row.PortCountMismatch++
				}
				if len(a.rails) > 0 && len(b.rails) > 0 {
					mismatch := len(a.rails) != len(b.rails)
					for rail, ports := range a.rails {
						mismatch = mismatch || len(ports) != len(b.rails[rail])
					}
					if mismatch {
						g.row.RailCountMismatch++
					}
				}
			}
		}
		for _, mask := range g.switches {
			if mask == 3 {
				g.row.SharedSwitches++
			}
		}
		out = append(out, g.row)
	}
	slices.SortFunc(out, func(a, b api.TopologyBioFabricPlaneReview) int { return strings.Compare(a.Key, b.Key) })
	return out
}

func bioReviewPage[T any](items []T, after string, key func(T) string) ([]T, string) {
	const pageSize = 12
	start := 0
	if after != "" {
		if i := slices.IndexFunc(items, func(item T) bool { return key(item) == after }); i >= 0 {
			start = i + 1
		}
	}
	end := min(start+pageSize, len(items))
	next := ""
	if end < len(items) {
		next = key(items[end-1])
	}
	return items[start:end], next
}

func bioRackLinks(groups []bioFabricGroup, rack uuid.UUID) []api.TopologyBioFabricRackLink {
	pairs := map[string]*api.TopologyBioFabricRackLink{}
	for _, edge := range groups {
		if !bioComplete(edge) || *edge.A == *edge.B || edge.AFacts.Access == "" || edge.BFacts.Access == "" ||
			edge.AFacts.Rack == nil || edge.BFacts.Rack == nil || *edge.AFacts.Rack != rack || *edge.BFacts.Rack != rack {
			continue
		}
		first, last, firstLabel, lastLabel := *edge.A, *edge.B, edge.ALabel, edge.BLabel
		if strings.Compare(first.String(), last.String()) > 0 {
			first, last, firstLabel, lastLabel = last, first, lastLabel, firstLabel
		}
		key := first.String() + ":" + last.String()
		pair := pairs[key]
		if pair == nil {
			pair = &api.TopologyBioFabricRackLink{Key: key, FirstDeviceId: first, LastDeviceId: last,
				FirstLabel: firstLabel, LastLabel: lastLabel, FocusCableId: *edge.Cable}
			pairs[key] = pair
		}
		pair.CableCount++
		purpose := bioSemanticToken(edge.Purpose)
		if purpose == "" {
			purpose = bioSemanticToken(strings.TrimPrefix(edge.Network, "purpose:"))
		}
		switch purpose {
		case "mlag_peer", "vpc_peer", "tor_peer", "peer_link", "mlag_peer_link", "vpc_peer_link":
			if pair.PeerCableCount == 0 {
				pair.FocusCableId = *edge.Cable
			}
			pair.PeerCableCount++
		}
	}
	out := make([]api.TopologyBioFabricRackLink, 0, len(pairs))
	for _, pair := range pairs {
		out = append(out, *pair)
	}
	slices.SortFunc(out, func(a, b api.TopologyBioFabricRackLink) int { return strings.Compare(a.Key, b.Key) })
	return out
}
