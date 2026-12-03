package cmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

type importEvidenceKey struct{}

func qualifiedSourcePort(reference string, scope ports.EndpointScope) string {
	if slot := strings.TrimSpace(scope.Slot); slot != "" {
		reference += fmt.Sprintf(" [slot=%q]", slot)
	}
	if channel := strings.TrimSpace(scope.Channel); channel != "" {
		reference += fmt.Sprintf(" [channel=%q]", channel)
	}
	return reference
}

func domainProvenance(r *http.Request, now time.Time, ref string) []byte {
	if source, ok := networkObservationSource(r); ok {
		v := source.Provenance
		v.ReceivedAt = now
		v.EvidenceRef = ref
		raw, _ := json.Marshal([]c.CmdbProvenanceRef{v})
		return raw
	}

	evidence, ok := r.Context().Value(importEvidenceKey{}).(ports.ImportEvidence)
	if !ok {
		return manualHardwareProvenance(now, ref)
	}
	source := evidence.ImportID.String() + "/" + evidence.ChunkID.String() + "/" + evidence.DecisionID.String()
	out := []c.CmdbProvenanceRef{}
	for _, id := range evidence.EvidenceIDs {
		out = append(out, c.CmdbProvenanceRef{SourceSystem: "kickoff", SourceObjectId: &source, SourceRevisionId: evidence.SourceRevisionID.String(), EvidenceRef: id.String(), ObservedAt: now, ReceivedAt: now, AuthorityPolicyRevision: authorityRevision})
	}
	raw, _ := json.Marshal(out)
	return raw
}

// Planning only resolves exact names/IDs within this project. Ambiguity stays
// unresolved; neither a missing endpoint nor a rack geometry is invented.
func (s *Service) PlanImportRelations(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, inputs []ports.ImportRelationQuery) (map[string]ports.ImportRelationPlan, error) {
	if len(inputs) == 0 || len(inputs) > 200 {
		return nil, iam.Invalid
	}
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, dep, "cmdb.assets.read", false); e != nil {
		return nil, e
	}
	names := []string{}
	ids := []uuid.UUID{}
	rackKeys, rackResources := []string{}, []string{}
	for _, q := range inputs {
		names = append(names, q.AssetName, q.RackName, q.ParentName)
		if q.AssetID != nil {
			ids = append(ids, *q.AssetID)
		}
		if q.RackID != nil {
			ids = append(ids, *q.RackID)
		}
		if q.RackPlanningKey != "" {
			rackKeys = append(rackKeys, q.RackPlanningKey)
			rackResources = append(rackResources, q.RackResourceKey)
		}
		for i, ep := range []string{q.EndpointA, q.EndpointB} {
			if id, e := uuid.Parse(ep); e == nil {
				ids = append(ids, id)
			} else if a, _, ok := ports.SplitEndpoint(ep, q.SourceEndpointOwners[i]); ok {
				names = append(names, a)
				if id, e := uuid.Parse(a); e == nil {
					ids = append(ids, id)
				}
			}
		}
	}
	type ref struct {
		id         uuid.UUID
		name, kind string
		revision   int64
	}
	byName := map[string][]ref{}
	byID := map[uuid.UUID]ref{}
	byRackKey, byRackResource := map[string]ref{}, map[string][]ref{}
	columns, rackJoin, rackFilter := `''::text,''::text`, "", ""
	args := []any{p.TenantID, project, dep, names, ids}
	if len(rackKeys) > 0 {
		columns = `coalesce(x.planned_asset_key,''),coalesce(x.attributes#>>'{reviewed_import,engineering,location.rack_resource_key}','')`
		rackJoin = `LEFT JOIN cmdb.asset x ON x.tenant_id=c.tenant_id AND x.ci_id=c.ci_id AND x.asset_type='rack'`
		rackFilter = ` OR x.planned_asset_key=ANY($6::text[])
 OR x.attributes#>>'{reviewed_import,engineering,location.rack_resource_key}'=ANY($7::text[])`
		args = append(args, rackKeys, rackResources)
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT DISTINCT c.ci_id,c.display_name,c.ci_type,c.revision,`+columns+`
 FROM cmdb.ci c JOIN cmdb.project_ci_assignment a USING(tenant_id,ci_id) `+rackJoin+`
 WHERE c.tenant_id=$1 AND a.project_id=$2 AND ($3::uuid IS NULL OR a.deployment_id=$3)
 AND a.recorded_to IS NULL AND tstzrange(a.valid_from,a.valid_to,'[)') @> now()
 AND (c.display_name=ANY($4::text[]) OR c.ci_id=ANY($5::uuid[])`+rackFilter+`)`, args...)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var v ref
		var planningKey, resource string
		if e = rows.Scan(&v.id, &v.name, &v.kind, &v.revision, &planningKey, &resource); e != nil {
			rows.Close()
			return nil, e
		}
		byName[v.name] = append(byName[v.name], v)
		byID[v.id] = v
		if planningKey != "" {
			byRackKey[planningKey] = v
		}
		if resource != "" {
			byRackResource[resource] = append(byRackResource[resource], v)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	lookup := func(name string, id *uuid.UUID) (ref, bool) {
		if id == nil {
			if parsed, e := uuid.Parse(name); e == nil {
				id = &parsed
			}
		}
		if id != nil {
			v, ok := byID[*id]
			return v, ok
		}
		if len(byName[name]) == 1 {
			return byName[name][0], true
		}
		return ref{}, false
	}
	lookupRack := func(q ports.ImportRelationQuery, name string) (ref, bool) {
		if q.RackID != nil || q.RackPlanningKey == "" {
			return lookup(name, q.RackID)
		}
		if r, ok := byRackKey[q.RackPlanningKey]; ok {
			return r, true
		}
		if matched := byRackResource[q.RackResourceKey]; len(matched) == 1 {
			return matched[0], true
		}
		return ref{}, false
	}
	// Endpoint references accept canonical UUID or the unambiguous asset/name form.
	type endpoint struct {
		id, owner                               uuid.UUID
		revision, ownerRevision                 int64
		name                                    string
		kind, specification, purpose, factState string
		speeds                                  []int
		mac                                     *string
		physicalPort                            *uuid.UUID
		component                               *uuid.UUID
		guid                                    *string
		slot                                    string
	}
	endpoints := map[string][]endpoint{}
	eps := []string{}
	endpointRefs := []uuid.UUID{}
	for _, q := range inputs {
		eps = append(eps, q.EndpointA, q.EndpointB, q.AssetName+"/"+q.EndpointName)
		for _, ref := range []string{q.EndpointA, q.EndpointB} {
			if id, err := uuid.Parse(ref); err == nil {
				endpointRefs = append(endpointRefs, id)
			}
		}
		if q.EndpointAScope != (ports.EndpointScope{}) {
			eps = append(eps, qualifiedSourcePort(q.EndpointA, q.EndpointAScope))
		}
		if q.EndpointBScope != (ports.EndpointScope{}) {
			eps = append(eps, qualifiedSourcePort(q.EndpointB, q.EndpointBScope))
		}
	}
	allIDs := []uuid.UUID{}
	for id := range byID {
		allIDs = append(allIDs, id)
	}
	// 限定本批设备及显式端点，再解析规划名和回采后的显示名。
	rows, e = s.IAM.Pool.Query(ctx, `WITH candidates AS (
 SELECT ep.ci_id FROM cmdb.termination_point ep
 WHERE ep.tenant_id=$1 AND ep.asset_id=ANY($5::uuid[])
 UNION
 SELECT ep.ci_id FROM cmdb.hardware_component_period h
 JOIN cmdb.termination_point ep ON ep.tenant_id=h.tenant_id AND ep.asset_id IS NULL AND ep.component_id=h.ci_id
 WHERE h.tenant_id=$1 AND h.root_asset_id=ANY($5::uuid[]) AND h.recorded_to IS NULL
 AND tstzrange(h.valid_from,h.valid_to,'[)') @> now()
 UNION
 SELECT unnest($6::uuid[])
 ), scoped AS MATERIALIZED (
 SELECT DISTINCT ep.tenant_id,ep.ci_id,ep.endpoint_kind,a.ci_id AS owner_id,h.slot_id,ep.component_id,ep.ib_port_guid
 FROM candidates k JOIN cmdb.termination_point ep ON ep.tenant_id=$1 AND ep.ci_id=k.ci_id
 LEFT JOIN cmdb.hardware_component_period h ON h.tenant_id=ep.tenant_id AND h.ci_id=ep.component_id AND h.recorded_to IS NULL AND tstzrange(h.valid_from,h.valid_to,'[)') @> now()
 JOIN cmdb.project_ci_assignment a ON a.tenant_id=ep.tenant_id AND a.ci_id=coalesce(ep.asset_id,h.root_asset_id)
 WHERE a.project_id=$2 AND ($3::uuid IS NULL OR a.deployment_id=$3) AND a.recorded_to IS NULL
 AND tstzrange(a.valid_from,a.valid_to,'[)') @> now()
 )
 SELECT DISTINCT ep.ci_id,owner.ci_id,ci.revision,owner.revision,owner.display_name||'/'||names.name,ep.endpoint_kind,coalesce(np.port_kind,ni.interface_kind,''),coalesce(ni.network_purpose,''),coalesce(np.fact_state,ni.fact_state,''),coalesce(np.supported_speed_bps,'{}'::bigint[]),ni.mac_address::text,ni.port_id,coalesce(hs.slot_name,''),ep.component_id,ep.ib_port_guid
 FROM scoped ep JOIN cmdb.ci ci ON ci.ci_id=ep.ci_id
 JOIN cmdb.ci owner ON owner.ci_id=ep.owner_id
 LEFT JOIN cmdb.hardware_slot hs ON hs.tenant_id=ep.tenant_id AND hs.ci_id=ep.slot_id
 LEFT JOIN LATERAL (
   SELECT p.ci_id,p.name,p.port_kind,p.fact_state,p.supported_speed_bps
   FROM cmdb.network_port_period p
   WHERE p.tenant_id=ep.tenant_id AND p.ci_id=ep.ci_id AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()
   ORDER BY (p.fact_state='planned') DESC,p.recorded_from DESC LIMIT 1
 ) np ON true
 LEFT JOIN cmdb.network_interface_period ni ON ni.tenant_id=ep.tenant_id AND ni.ci_id=ep.ci_id AND ni.recorded_to IS NULL AND tstzrange(ni.valid_from,ni.valid_to,'[)') @> now()
 CROSS JOIN LATERAL unnest(ARRAY[ci.display_name,NULLIF(np.name,ci.display_name)]) names(name)
 WHERE ci.lifecycle_state<>'retired' AND (np.ci_id IS NOT NULL OR ni.ci_id IS NOT NULL)
 AND names.name IS NOT NULL
 AND (ep.ci_id=ANY($6::uuid[]) OR owner.display_name||'/'||names.name=ANY($4::text[]) OR owner.ci_id::text||'/'||names.name=ANY($4::text[]))`, p.TenantID, project, dep, eps, allIDs, endpointRefs)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var v endpoint
		if e = rows.Scan(&v.id, &v.owner, &v.revision, &v.ownerRevision, &v.name, &v.kind, &v.specification, &v.purpose, &v.factState, &v.speeds, &v.mac, &v.physicalPort, &v.slot, &v.component, &v.guid); e != nil {
			rows.Close()
			return nil, e
		}
		idKey := v.id.String()
		if v.kind != "port" || len(endpoints[idKey]) == 0 {
			endpoints[idKey] = append(endpoints[idKey], v)
		}
		endpoints[v.name] = append(endpoints[v.name], v)
		if owner, ok := byID[v.owner]; ok {
			key := v.owner.String() + "/" + strings.TrimPrefix(v.name, owner.name+"/")
			endpoints[key] = append(endpoints[key], v)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}

	// Batch-read existing temporal relationships for duplicate detection.
	type placement struct {
		id                     uuid.UUID
		revision, rackRevision int64
		state, rackName        string
		rack                   uuid.UUID
		start, height          float64
		face                   string
	}
	placements := map[uuid.UUID][]placement{}
	rows, e = s.IAM.Pool.Query(ctx, `SELECT p.asset_id,p.rack_id,p.u_start,p.u_height,p.mounting_face,p.placement_id,p.revision,p.fact_state,r.revision,r.display_name FROM cmdb.rack_placement_period p JOIN cmdb.ci r ON r.ci_id=p.rack_id WHERE p.tenant_id=$1 AND p.asset_id=ANY($2::uuid[]) AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()`, p.TenantID, allIDs)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var asset uuid.UUID
		var v placement
		if e = rows.Scan(&asset, &v.rack, &v.start, &v.height, &v.face, &v.id, &v.revision, &v.state, &v.rackRevision, &v.rackName); e != nil {
			rows.Close()
			return nil, e
		}
		placements[asset] = append(placements[asset], v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	endpointIDs := []uuid.UUID{}
	for _, refs := range endpoints {
		for _, ref := range refs {
			endpointIDs = append(endpointIDs, ref.id)
		}
	}
	type connection struct {
		id       uuid.UUID
		revision int64
		state    string
	}
	links := map[string]connection{}
	rows, e = s.IAM.Pool.Query(ctx, `SELECT c.endpoint_a_id,c.endpoint_b_id,c.ci_id,p.revision,p.fact_state FROM cmdb.physical_connection c JOIN cmdb.connection_period p ON p.tenant_id=c.tenant_id AND p.connection_id=c.ci_id WHERE c.tenant_id=$1 AND c.endpoint_a_id=ANY($2::uuid[]) AND c.endpoint_b_id=ANY($2::uuid[]) AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()`, p.TenantID, endpointIDs)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var a, b uuid.UUID
		var link connection
		if e = rows.Scan(&a, &b, &link.id, &link.revision, &link.state); e != nil {
			rows.Close()
			return nil, e
		}
		links[a.String()+b.String()] = link
		links[b.String()+a.String()] = link
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := map[string]ports.ImportRelationPlan{}
	for _, q := range inputs {
		plan := ports.ImportRelationPlan{Revisions: map[string]int64{}, Action: q.Action}
		if q.Action != "" && q.Action != "add" && q.Action != "replace" && q.Action != "remove" {
			plan.Issue = "RELATION_ACTION_INVALID"
			plan.Summary = "Choose add, replace or remove"
			out[q.ItemID] = plan
			continue
		}
		switch q.Kind {
		case "asset_assembly":
			child, cok := lookup(q.AssetName, q.AssetID)
			parent, pok := lookup(q.ParentName, nil)
			if q.RackPlanningKey != "" {
				parent, pok = lookupRack(q, q.ParentName)
			}
			if !cok || !pok {
				plan.Issue = "ASSEMBLY_IDENTITIES_REQUIRED"
				plan.Summary = "Await committed assembly assets"
				break
			}
			if child.id == parent.id || strings.TrimSpace(q.AssemblyTemplatePath) == "" {
				return nil, iam.Invalid
			}
			plan.OwnerID = &child.id
			plan.ParentAssetID = &parent.id
			plan.AssemblyTemplatePath = q.AssemblyTemplatePath
			plan.Revisions[child.id.String()] = child.revision
			plan.Revisions[parent.id.String()] = parent.revision
			plan.Summary = parent.name + " → " + child.name
		case "port", "interface":
			owner, ok := lookup(q.AssetName, q.AssetID)
			if !ok {
				plan.Issue = "ENDPOINT_OWNER_REQUIRED"
				plan.Summary = "Resolve one project asset for this endpoint"
				break
			}
			if q.EndpointName == "" {
				plan.Issue = "ENDPOINT_NAME_REQUIRED"
				plan.Summary = "An explicit endpoint name is required"
				break
			}
			var boundPort *uuid.UUID
			if q.Kind == "interface" && q.EndpointA != "" {
				matches := slices.DeleteFunc(slices.Clone(endpoints[q.EndpointA]), func(ep endpoint) bool {
					return ep.kind != "port" || ep.owner != owner.id
				})
				if len(matches) == 0 {
					plan.Issue = "INTERFACE_PORT_DEPENDENCY"
					plan.Summary = "Await the explicitly named physical port"
					break
				}
				if len(matches) != 1 || matches[0].owner != owner.id || matches[0].factState == "" {
					plan.Issue = "ENDPOINT_SPECIFICATION_CONFLICT"
					plan.Summary = "The interface binding must identify one physical port on the same device"
					break
				}
				port := matches[0]
				boundPort = &port.id
				plan.Revisions[port.id.String()] = port.revision
			}
			existing := endpoints[owner.id.String()+"/"+q.EndpointName]
			if boundPort != nil && q.EndpointA != "" {
				// NOS interfaces can intentionally share the bound physical port's name.
				existing = slices.DeleteFunc(slices.Clone(existing), func(ep endpoint) bool { return ep.id == *boundPort })
			}
			if len(existing) > 0 {
				if len(existing) == 1 {
					ep := existing[0]
					same := ep.kind == q.Kind
					if q.Kind == "port" {
						a, b := slices.Clone(ep.speeds), slices.Clone(q.SupportedSpeeds)
						slices.Sort(a)
						slices.Sort(b)
						// A prior generic planning port is a reusable stable endpoint, not
						// a contradictory installed technology. Retain its fact; the
						// exact model/source capability stays in the new candidate.
						compatibleKind := ep.specification == q.PortKind || ep.factState == "planned" && (ep.specification == "physical" || ep.specification == "unknown")
						if q.GeneratedPlanning && ep.kind == "port" && ep.factState == "planned" && compatibleKind &&
							q.PortKind != "" && q.PortKind != "unknown" && q.PortKind != "physical" && len(b) > 0 &&
							(len(a) == 0 || ep.specification != q.PortKind && slices.Equal(a, b)) {
							plan.EnrichPortID, plan.OwnerID = &ep.id, &owner.id
							plan.Port = &c.CmdbPortRecord{Name: q.EndpointName, PortKind: q.PortKind, SupportedSpeedBps: q.SupportedSpeeds, ComponentId: ep.component, IbPortGuid: ep.guid, FactState: "planned", EvidenceRef: "pending-review"}
							plan.PortPlanning = q.PortPlanning
							plan.Revisions[owner.id.String()], plan.Revisions[ep.id.String()] = owner.revision, ep.revision
							plan.Summary = "Complete planned port capabilities: " + ep.name
							break
						}
						same = same && compatibleKind && slices.Equal(a, b)
					} else {
						same = same && ep.specification == q.InterfaceKind && ep.purpose == q.NetworkPurpose && (boundPort == nil || ep.physicalPort != nil && *ep.physicalPort == *boundPort) && (q.MAC == nil || ep.mac != nil && strings.EqualFold(*q.MAC, *ep.mac))
					}
					if same {
						plan.NoChangeCIID = &owner.id
						plan.Revisions[owner.id.String()] = owner.revision
						plan.Revisions[ep.id.String()] = ep.revision
						plan.Summary = "Reuse existing endpoint: " + ep.name
						break
					}
				}
				plan.Issue = "ENDPOINT_SPECIFICATION_CONFLICT"
				plan.Summary = "Existing endpoint differs from source; correct the source or review it in CMDB"
				break
			}
			plan.OwnerID = &owner.id
			plan.Revisions[owner.id.String()] = owner.revision
			plan.Summary = owner.name + "/" + q.EndpointName
			if q.Kind == "port" {
				if q.PortKind == "" || q.SupportedSpeeds == nil {
					plan.Issue = "PORT_SPECIFICATION_REQUIRED"
					plan.Summary = "Port kind and supported speeds must come from source evidence or a published model"
					break
				}
				plan.PortPlanning = q.PortPlanning
				plan.Port = &c.CmdbPortRecord{Name: q.EndpointName, PortKind: q.PortKind, SupportedSpeedBps: q.SupportedSpeeds, FactState: "planned", EvidenceRef: "pending-review"}
			} else {
				if q.InterfaceKind == "" || q.NetworkPurpose == "" {
					plan.Issue = "INTERFACE_SPECIFICATION_REQUIRED"
					plan.Summary = "Interface kind and network purpose must be explicit"
					break
				}
				plan.Interface = &c.CmdbInterfaceRecord{Name: q.EndpointName, InterfaceKind: q.InterfaceKind, NetworkPurpose: q.NetworkPurpose, MacAddress: q.MAC, PortId: boundPort, FactState: "planned", EvidenceRef: "pending-review"}
			}

		case "rack_placement":
			asset, ok := lookup(q.AssetName, q.AssetID)
			rack, rok := lookupRack(q, q.RackName)
			if !ok || !rok || rack.kind != "rack" {
				plan.Issue = "PLACEMENT_IDENTITIES_REQUIRED"
				plan.Summary = "Resolve one project asset and one rack before placement"
				break
			}
			plan.OwnerID = &asset.id
			plan.Revisions[asset.id.String()] = asset.revision
			plan.Revisions[rack.id.String()] = rack.revision
			plan.Summary = asset.name + " → " + rack.name
			old := placements[asset.id]
			if len(old) > 1 {
				plan.Issue = "PLACEMENT_AMBIGUOUS"
				plan.Summary = "Multiple active placements require reconciliation"
				break
			}
			if len(old) == 1 {
				previous := old[0]
				plan.Previous = fmt.Sprintf("%s · U %g + %g · %s", previous.rackName, previous.start, previous.height, previous.face)
				if q.Action == "remove" || q.Action == "replace" {
					if previous.state != "planned" {
						plan.Issue = "OBSERVED_RELATION_AUTHORITY_REQUIRED"
						plan.Summary = "Kickoff cannot replace observed hardware placement"
						break
					}
					if q.Action == "remove" && previous.rack != rack.id {
						plan.Issue = "PLACEMENT_SCOPE_CONFLICT"
						plan.Summary = "Removal must reference the current rack"
						break
					}
					plan.EndPlacementID = &previous.id
					plan.EndPlacementRevision = previous.revision
					plan.Revisions[previous.rack.String()] = previous.rackRevision
				} else if previous.rack == rack.id && previous.start == q.UStart && previous.height == q.UHeight && previous.face == q.MountingFace {
					plan.NoChangeCIID = &asset.id
					break
				} else {
					plan.Issue = "PLACEMENT_CHANGE_REVIEW_REQUIRED"
					plan.Summary = "Choose replace explicitly to review a planned placement change"
					break
				}
			} else if q.Action == "remove" {
				plan.NoChangeCIID = &asset.id
				plan.Summary = "No active placement to remove"
				break
			}
			if q.Action == "remove" {
				plan.Summary = "Remove planned placement: " + plan.Previous
				break
			}
			if q.UStart < 1 || q.UHeight <= 0 {
				plan.Issue = "PLACEMENT_GEOMETRY_REQUIRED"
				plan.Summary = "Source placement requires U position and U height"
				break
			}
			if q.MountingFace != "front" && q.MountingFace != "rear" && q.MountingFace != "both" {
				plan.Issue = "MOUNTING_FACE_REQUIRED"
				plan.Summary = "Confirm front, rear or both mounting faces"
				break
			}
			plan.Placement = &c.CmdbPlacementCreate{AssetCiId: asset.id, RackCiId: rack.id, UStart: float32(q.UStart), UHeight: float32(q.UHeight), MountingFace: c.CmdbPlacementCreateMountingFace(q.MountingFace), FactState: "planned", EvidenceRef: "pending-review"}
			plan.Summary = fmt.Sprintf("%s → %s · U %g + %g · %s", asset.name, rack.name, q.UStart, q.UHeight, q.MountingFace)
		case "physical_connection":
			if q.Action == "replace" {
				plan.Issue = "EXPLICIT_CONNECTION_REMOVAL_REQUIRED"
				plan.Summary = "Review the old endpoint pair for removal, then add the new pair"
				break
			}
			lookupPhysical := func(reference, explicitOwner string, scope ports.EndpointScope) []endpoint {
				// 整柜和托盘的路径可能拼成同一个字符串，端口只按所属 CI 解析。
				if ownerName, portName, qualified := ports.SplitEndpoint(reference, explicitOwner); qualified {
					owner, ok := lookup(ownerName, nil)
					if !ok {
						return nil
					}
					reference = owner.id.String() + "/" + portName
				}
				if scope == (ports.EndpointScope{}) {
					return endpoints[reference]
				}
				matches := slices.Clone(endpoints[qualifiedSourcePort(reference, scope)])
				if scope.Channel == "" && scope.Slot != "" {
					for _, port := range endpoints[reference] {
						if port.kind == "port" && port.slot == scope.Slot {
							matches = append(matches, port)
						}
					}
				}
				return matches
			}
			a := lookupPhysical(q.EndpointA, q.SourceEndpointOwners[0], q.EndpointAScope)
			b := lookupPhysical(q.EndpointB, q.SourceEndpointOwners[1], q.EndpointBScope)
			samePhysical := func(matches []endpoint) []endpoint {
				if len(matches) == 2 {
					for i, ep := range matches {
						other := matches[1-i]
						if ep.kind == "port" && other.physicalPort != nil && *other.physicalPort == ep.id {
							return matches[i : i+1]
						}
					}
				}
				return matches
			}
			a, b = samePhysical(a), samePhysical(b)
			if len(a) > 1 || len(b) > 1 || (len(a) == 1 && len(b) == 1 && a[0].id == b[0].id) {
				plan.Issue = "CONNECTION_ENDPOINT_AMBIGUOUS"
				plan.Summary = "Endpoint identity is ambiguous or both ends refer to the same port; resolve the conflicting identity"
				break
			}
			if (len(a) == 0 || len(b) == 0) && q.Action != "remove" {
				source := make([]ports.SourceEndpoint, 2)
				for i, side := range []struct {
					ref     string
					scope   ports.EndpointScope
					matches []endpoint
				}{{q.EndpointA, q.EndpointAScope, a}, {q.EndpointB, q.EndpointBScope, b}} {
					if len(side.matches) == 1 && side.matches[0].kind == "port" {
						ep := side.matches[0]
						source[i] = ports.SourceEndpoint{AssetID: ep.owner, Name: ep.name, PortID: &ep.id}
						continue
					}
					ownerName, portName, ok := ports.SplitEndpoint(side.ref, q.SourceEndpointOwners[i])
					owner, found := lookup(ownerName, nil)
					if ok && len(byName[ownerName]) > 1 {
						plan.Issue = "CONNECTION_ENDPOINT_AMBIGUOUS"
						plan.Summary = "More than one project device matches " + ownerName
						break
					}
					if ok && found && portName != "" {
						source[i] = ports.SourceEndpoint{AssetID: owner.id, Name: qualifiedSourcePort(portName, side.scope)}
					}
				}
				if plan.Issue != "" {
					break
				}
				plan.SourceEndpoints = source
				if source[0].AssetID != uuid.Nil && source[1].AssetID != uuid.Nil && source[0] != source[1] {
					plan.Summary = byID[source[0].AssetID].name + "/" + source[0].Name + " ↔ " + byID[source[1].AssetID].name + "/" + source[1].Name
					break
				}
			}
			if len(a) != 1 || len(b) != 1 || a[0].id == b[0].id {
				plan.Issue = "CONNECTION_ENDPOINTS_REQUIRED"
				plan.Summary = "Select two unambiguous existing project endpoints (asset/port or canonical ID)"
				break
			}
			plan.Connection = &c.CmdbConnectionCreate{ATerminationPointCiId: a[0].id, ZTerminationPointCiId: b[0].id, ConnectionType: "physical", FactState: "planned", ValidFrom: time.Time{}, SourceRef: "pending-review"}
			plan.EndpointOwners = [2]uuid.UUID{a[0].owner, b[0].owner}
			for _, v := range []endpoint{a[0], b[0]} {
				plan.Revisions[v.id.String()] = v.revision
				plan.Revisions[v.owner.String()] = v.ownerRevision
			}
			plan.Summary = a[0].name + " ↔ " + b[0].name
			if previous, ok := links[a[0].id.String()+b[0].id.String()]; ok {
				plan.Revisions[previous.id.String()] = previous.revision
				if q.Action == "remove" {
					if previous.state != "planned" {
						plan.Issue = "OBSERVED_RELATION_AUTHORITY_REQUIRED"
						plan.Summary = "Kickoff cannot remove an observed connection"
						break
					}
					plan.EndConnectionID = &previous.id
					plan.EndConnectionRevision = previous.revision
					plan.OwnerID = &a[0].owner
					plan.Previous = plan.Summary
					plan.Summary = "Remove planned connection: " + plan.Summary
					plan.Connection = nil
				} else {
					plan.NoChangeCIID = &previous.id
				}
			} else if q.Action == "remove" {
				owner := a[0].owner
				plan.NoChangeCIID = &owner
				plan.Summary = "No active connection to remove"
			}
		default:
			plan.Issue = "DOMAIN_RESOLUTION_REQUIRED"
			plan.Summary = "Resolve typed component dependencies before committing"
		}
		out[q.ItemID] = plan
	}
	return out, nil
}
func (s *Service) ApplyImportRelation(ctx context.Context, tx pgx.Tx, p iam.Principal, evidence ports.ImportEvidence, project uuid.UUID, dep *uuid.UUID, plan ports.ImportRelationPlan) (ports.ImportResult, error) {
	out := ports.ImportResult{}
	if evidence.DecisionID == uuid.Nil || len(evidence.EvidenceIDs) == 0 || plan.Issue != "" {
		return out, iam.Invalid
	}
	if e := s.Projects.CheckEngineeringScope(ctx, tx, &p, project, dep, "cmdb.assets.update", true); e != nil {
		return out, e
	}
	r := importContext(context.WithValue(ctx, importEvidenceKey{}, evidence), &p)
	if len(plan.SourceEndpoints) > 0 {
		return s.applySourceConnection(r, tx, evidence, project, dep, plan.SourceEndpoints)
	}

	ids := []uuid.UUID{}
	for key := range plan.Revisions {
		id, e := uuid.Parse(key)
		if e != nil {
			return out, e
		}
		ids = append(ids, id)
	}
	rows, e := tx.Query(ctx, `SELECT ci_id,revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=ANY($2::uuid[]) ORDER BY ci_id FOR UPDATE`, p.TenantID, ids)
	if e != nil {
		return out, e
	}
	count := 0
	for rows.Next() {
		var id uuid.UUID
		var revision int64
		if e = rows.Scan(&id, &revision); e != nil {
			rows.Close()
			return out, e
		}
		if plan.Revisions[id.String()] != revision {
			rows.Close()
			return out, failure(412, "REVISION_MISMATCH", "Review changed relation dependencies again")
		}
		count++
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if count != len(ids) {
		return out, iam.Missing
	}
	if plan.NoChangeCIID != nil {
		out.CIID = *plan.NoChangeCIID
		out.Revision = plan.Revisions[out.CIID.String()]
		out.Revisions = plan.Revisions
		return out, nil
	}
	effective := time.Now().UTC()
	var cableRevisions map[string]int64
	if plan.EndPlacementID != nil {
		if _, e = s.applyPlacement(r, tx, *plan.EndPlacementID, plan.EndPlacementRevision, c.CmdbPlacementCreate{}, c.CmdbPlacementPatch{}, c.CmdbPlacementClose{ValidTo: effective, EvidenceRef: evidence.EvidenceIDs[0].String()}, true); e != nil {
			return out, e
		}
	}
	if plan.EndConnectionID != nil {
		if _, e = s.applyConnectionClose(r, tx, *plan.EndConnectionID, plan.EndConnectionRevision, c.CmdbConnectionClose{ValidTo: effective, EvidenceRef: evidence.EvidenceIDs[0].String()}); e != nil {
			return out, e
		}
	}
	var result commandResult
	if plan.ParentAssetID != nil && plan.OwnerID != nil {
		id := *plan.OwnerID
		tag, e := tx.Exec(ctx, `UPDATE cmdb.asset SET parent_asset_id=$3,assembly_template_path=$4 WHERE tenant_id=$1 AND ci_id=$2 AND fact_state='planned'`, p.TenantID, id, plan.ParentAssetID, plan.AssemblyTemplatePath)
		if e != nil {
			return out, e
		}
		if tag.RowsAffected() != 1 {
			return out, failure(409, "ASSEMBLY_FACT_AUTHORITY_REQUIRED", "Observed asset assembly cannot be changed by planning")
		}

		revision := plan.Revisions[id.String()] + 1
		if _, e := tx.Exec(ctx, `UPDATE cmdb.ci SET revision=$3,updated_at=clock_timestamp() WHERE tenant_id=$1 AND ci_id=$2`, p.TenantID, id, revision); e != nil {
			return out, e
		}
		if e := s.change(r, tx, id, revision, "AssetAssemblyLinked", []string{"parent_asset_id", "assembly_template_path"}); e != nil {
			return out, e
		}
		out.CIID = id
		out.Revision = revision
		out.Revisions = map[string]int64{id.String(): revision}
		return out, nil
	}
	if plan.Port != nil || plan.Interface != nil {
		if plan.OwnerID == nil {
			return out, iam.Invalid
		}
		owner := *plan.OwnerID
		if _, e = s.authorize(r, tx, owner, "cmdb.assets.update"); e != nil {
			return out, e
		}
		if e = s.writeScope(r, tx, owner); e != nil {
			return out, e
		}
		now := time.Now().UTC()
		var body any
		if plan.Port != nil {
			in := *plan.Port
			in.FactState = "planned"
			in.ValidFrom = now
			in.EvidenceRef = evidence.EvidenceIDs[0].String()
			if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.PortKind) == "" || in.SupportedSpeedBps == nil {
				return out, iam.Invalid
			}
			for _, speed := range in.SupportedSpeedBps {
				if speed < 0 {
					return out, iam.Invalid
				}
			}
			portRequest := r.WithContext(context.WithValue(r.Context(), planningPortTopologyKey{}, plan.PortPlanning))
			var endpoint uuid.UUID
			if plan.EnrichPortID != nil {
				endpoint = *plan.EnrichPortID
			}
			body, e = s.applyEndpoint(portRequest, tx, *p.TenantID, owner, now, endpoint, "port", in.Name, in.ComponentId, "planned", now, in.EvidenceRef, in.IbPortGuid, nil, in)
		} else {
			in := *plan.Interface
			in.FactState = "planned"
			in.ValidFrom = now
			in.EvidenceRef = evidence.EvidenceIDs[0].String()
			if in.MacAddress != nil {
				key, err := NormalizeIdentity(c.CmdbIdentityKey{Provider: "kickoff", EntityFamily: "interface", IdentifierType: "mac_address", IdentifierValue: *in.MacAddress})
				if err != nil {
					return out, err
				}
				in.MacAddress = &key.IdentifierValue
			}
			body, e = s.applyEndpoint(r, tx, *p.TenantID, owner, now, uuid.Nil, "interface", in.Name, in.ComponentId, "planned", now, in.EvidenceRef, nil, in.MacAddress, in)
		}
		if e != nil {
			return out, e
		}
		_ = body
		if _, e = tx.Exec(ctx, `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, p.TenantID, owner, now); e != nil {
			return out, e
		}
		if e = s.change(r, tx, owner, plan.Revisions[owner.String()]+1, "NetworkEndpointRecorded", []string{"network_endpoint"}); e != nil {
			return out, e
		}
		out.CIID = owner
	} else if plan.Placement != nil {
		in := *plan.Placement
		in.ValidFrom = effective
		in.EvidenceRef = evidence.EvidenceIDs[0].String()
		in.FactState = "planned"
		result, e = s.applyPlacement(r, tx, uuid.Nil, 0, in, c.CmdbPlacementPatch{}, c.CmdbPlacementClose{}, false)
		out.CIID = in.AssetCiId
	} else if plan.Connection != nil {
		in := *plan.Connection
		in.ValidFrom = effective
		in.SourceRef = evidence.EvidenceIDs[0].String()
		in.FactState = "planned"
		for _, id := range []uuid.UUID{in.ATerminationPointCiId, in.ZTerminationPointCiId} {
			if _, e = s.authorize(r, tx, id, "cmdb.assets.update"); e != nil {
				return out, e
			}
		}
		connectionID := uuid.New()
		if plan.NewPlanningCableName != "" && in.CableCiId == nil {
			cable, err := s.createImportedCable(r, tx, evidence, project, dep, connectionID, plan.NewPlanningCableName)
			if err != nil {
				return out, err
			}
			cableRevisions = cable.Revisions
			in.CableCiId = &cable.CIID
			// The cable assignment becomes effective in this same transaction.
			in.ValidFrom = time.Now().UTC()
		}
		var planning *planningConnectionInput
		if plan.NewConnectionPlanning != nil {
			planning = &planningConnectionInput{project: project, deployment: dep, fields: plan.NewConnectionPlanning}
		}
		result, e = s.recordConnection(r, tx, connectionID, in, planning)
		out.CIID = result.ID
		out.ConnectionPlanningApplied = planning != nil
	} else if plan.Action == "remove" && plan.OwnerID != nil {
		out.CIID = *plan.OwnerID
	} else {
		return out, iam.Invalid
	}
	if e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT revision FROM cmdb.ci WHERE ci_id=$1 AND tenant_id=$2`, out.CIID, p.TenantID).Scan(&out.Revision); e != nil {
		return out, e
	}

	out.Revisions = map[string]int64{out.CIID.String(): out.Revision}
	for key, revision := range cableRevisions {
		out.Revisions[key] = revision
	}
	rows, e = tx.Query(ctx, `SELECT ci_id,revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=ANY($2::uuid[])`, p.TenantID, ids)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var id uuid.UUID
		var revision int64
		if e = rows.Scan(&id, &revision); e != nil {
			rows.Close()
			return out, e
		}
		out.Revisions[id.String()] = revision
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	return out, nil
}
