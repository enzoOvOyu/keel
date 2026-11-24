package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// A rack-internal management switch becomes an implementation candidate only
// when the fixed project snapshot contains its uplink to separate network gear.
const fabricNetworkTypes = "('switch','router','network_device','firewall','load_balancer')"
const fabricImplementationDevice = `v.asset_type IN ` + fabricNetworkTypes + `
 AND (v.parent_asset_id IS NULL
   OR coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,device_role}','') IS DISTINCT FROM 'assembly_management_switch'
   OR EXISTS (
     SELECT 1 FROM (
       SELECT p.period_id,p.owner_asset_b_id peer_id FROM cmdb.connection_period p
        WHERE p.tenant_id=v.tenant_id AND p.owner_asset_a_id=v.ci_id AND p.fact_state=v.fact_state
       UNION ALL
       SELECT p.period_id,p.owner_asset_a_id peer_id FROM cmdb.connection_period p
        WHERE p.tenant_id=v.tenant_id AND p.owner_asset_b_id=v.ci_id AND p.fact_state=v.fact_state
     ) links
     JOIN cmdb.revision_member wire ON wire.tenant_id=v.tenant_id AND wire.revision_id=$2 AND wire.section='connections' AND wire.connections_ref=links.period_id
     JOIN cmdb.revision_member member ON member.tenant_id=v.tenant_id AND member.revision_id=$2 AND member.section='assets' AND member.object_id=links.peer_id
     JOIN cmdb.asset_version peer ON peer.tenant_id=member.tenant_id AND peer.ci_id=member.assets_ref AND peer.revision=member.version_number
     WHERE peer.asset_type IN ` + fabricNetworkTypes + ` AND peer.parent_asset_id IS DISTINCT FROM v.parent_asset_id
   ))`

// NetworkDeviceIDs resolves immutable instance members, never model templates or live latest.
// Selection is optional. The captured project role excludes spares while
// preserving registered non-switch peers as connection evidence.
func (s *Service) NetworkDeviceIDs(ctx context.Context, p iam.Principal, revision uuid.UUID, selected []uuid.UUID) ([]uuid.UUID, error) {
	if _, err := s.ReadRevision(ctx, p, revision); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `WITH spares AS (`+fabricSnapshotSpareIDs+`)
SELECT v.ci_id,v.ci_id IN (SELECT object_id FROM spares)
FROM cmdb.revision_member rm
JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND v.asset_type NOT IN ('rack','cable')
  AND (coalesce(cardinality($3::uuid[]),0)=0 OR v.ci_id=ANY($3)) ORDER BY v.ci_id`, p.TenantID, revision, selected)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []uuid.UUID{}
	found := 0
	for rows.Next() {
		var id uuid.UUID
		var spare bool
		if err = rows.Scan(&id, &spare); err != nil {
			return nil, err
		}
		found++
		if !spare {
			ids = append(ids, id)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(selected) > 0 {
		unique := map[uuid.UUID]bool{}
		for _, id := range selected {
			unique[id] = true
		}
		if len(unique) != found {
			return nil, failure(422, "NETWORK_DEVICE_NOT_IN_REVISION", "A selected device is not a registered device in this fixed project revision")
		}
	}
	return ids, nil
}

func (s *Service) fabricInput(w http.ResponseWriter, r *http.Request) error {
	project, err := nonzeroID(r, "projectId")
	if err != nil {
		return err
	}
	revision, err := uuid.Parse(r.URL.Query().Get("cmdb_revision_id"))
	if err != nil {
		return iam.Invalid
	}
	release, err := uuid.Parse(r.URL.Query().Get("kickoff_release_id"))
	if err != nil {
		return iam.Invalid
	}
	var ip *uuid.UUID
	if raw := r.URL.Query().Get("ip_plan_revision_id"); raw != "" {
		id, e := uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
		ip = &id
	}
	var dep *uuid.UUID
	if raw := r.URL.Query().Get("deployment_id"); raw != "" {
		id, e := uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
		dep = &id
	}
	if err = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, iam.Current(r), project, dep, "cmdb.assets.read", false); err != nil {
		return err
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil {
			return iam.Invalid
		}
	}
	selection := []uuid.UUID{}
	if raw := r.URL.Query().Get("asset_id"); raw != "" {
		id, e := uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
		selection = append(selection, id)
	}
	out, err := s.readFabricInput(r.Context(), *iam.Current(r), project, dep, revision, release, ip, r.URL.Query().Get("section"), r.URL.Query().Get("cursor"), limit, selection)
	if err != nil {
		return err
	}
	iam.EngineeringAudit(r, &project, dep)
	raw, _ := json.Marshal(out)
	var header struct {
		Hash string `json:"source_snapshot_hash"`
	}
	if json.Unmarshal(raw, &header) == nil {
		w.Header().Set("ETag", `"`+header.Hash+`"`)
	}
	iam.JSON(w, 200, out)
	return nil
}

// ReadFabricInput is the CMDB-owned public domain projection also used by Fabric.
// The release owner authorizes its fixed membership; CMDB never reads Kickoff tables.
func (s *Service) ReadFabricInput(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, revision, release uuid.UUID, ip *uuid.UUID, section, cursor string, limit int) (c.CmdbFabricInputResponse, error) {
	return s.readFabricInput(ctx, p, project, dep, revision, release, ip, section, cursor, limit, nil)
}
func (s *Service) ReadFabricInputForDevices(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, revision, release uuid.UUID, ip *uuid.UUID, section, cursor string, limit int, ids []uuid.UUID) (c.CmdbFabricInputResponse, error) {
	return s.readFabricInputQuery(ctx, p, project, dep, revision, release, ip, section, cursor, limit, ids, "", true, false)
}
func (s *Service) readFabricInput(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, revision, release uuid.UUID, ip *uuid.UUID, section, cursor string, limit int, selection []uuid.UUID) (c.CmdbFabricInputResponse, error) {
	return s.readFabricInputQuery(ctx, p, project, dep, revision, release, ip, section, cursor, limit, selection, "", false, false)
}

type FabricDeviceListOptions struct {
	Rack      string
	NameOrder string
}

// ReadFabricDevicePage retains CMDB ownership and fixed Release/authorization semantics.
// nil selection means the entire Release; a non-nil empty selection means no matches.
func (s *Service) ReadFabricDevicePage(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, revision, release uuid.UUID, ip *uuid.UUID, selection []uuid.UUID, search, cursor string, limit int, options ...FabricDeviceListOptions) (c.CmdbFabricDevicesPage, error) {
	page, err := s.readFabricInputQuery(ctx, p, project, dep, revision, release, ip, "devices", cursor, limit, selection, strings.TrimSpace(search), selection != nil, true, options...)
	if err != nil {
		return c.CmdbFabricDevicesPage{}, err
	}
	return page.AsCmdbFabricDevicesPage()
}
func (s *Service) fabricInputMembership(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, revision, release uuid.UUID, ip *uuid.UUID, selection []uuid.UUID) (c.CmdbRevisionManifest, []uuid.UUID, string, error) {
	r := importContext(ctx, &p)
	m, err := s.revisionAccess(r, s.IAM.Pool, revision, false)
	if err != nil {
		return m, nil, "", err
	}
	if m.ProjectId != project || !sameID(m.DeploymentId, dep) {
		return m, nil, "", iam.Missing
	}
	if p.ProjectID != nil && *p.ProjectID != project {
		return m, nil, "", iam.Denied
	}
	if s.FabricRelease == nil {
		return m, nil, "", iam.Unavailable
	}
	ids, hash, err := s.FabricRelease(ctx, p, m, release, ip)
	if err != nil {
		return m, nil, "", err
	}
	if len(selection) > 0 {
		allowed := map[uuid.UUID]bool{}
		for _, id := range ids {
			allowed[id] = true
		}
		for _, id := range selection {
			if !allowed[id] {
				return m, nil, "", iam.Denied
			}
		}
	}
	return m, ids, hash, nil
}

func (s *Service) readFabricInputQuery(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, revision, release uuid.UUID, ip *uuid.UUID, section, cursor string, limit int, selection []uuid.UUID, search string, restrict bool, networkOnly bool, options ...FabricDeviceListOptions) (c.CmdbFabricInputResponse, error) {
	var out c.CmdbFabricInputResponse
	m, ids, hash, err := s.fabricInputMembership(ctx, p, project, dep, revision, release, ip, selection)
	if err != nil {
		return out, err
	}
	if section != "connections" && (len(selection) > 0 || restrict) {
		ids = selection
	}
	r := importContext(ctx, &p)
	access, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return out, e
	}
	bindingParts := []any{project, dep, release, revision, ip, section, hash, selection, search, restrict, networkOnly, access.TenantGrant, json.RawMessage(access.Grants), json.RawMessage(access.Pending)}
	var list FabricDeviceListOptions
	if len(options) > 0 {
		list = options[0]
		if section != "devices" || list.NameOrder != "" && list.NameOrder != "asc" && list.NameOrder != "desc" {
			return out, iam.Invalid
		}
		if list != (FabricDeviceListOptions{}) {
			bindingParts = append(bindingParts, list)
		}
	}
	b, _ := json.Marshal(bindingParts)
	q := r.URL.Query()
	q.Set("limit", strconv.Itoa(limit))
	q.Set("cursor", cursor)
	r.URL.RawQuery = q.Encode()
	after, binding, limit, err := catalogCursor(r, "fabric-input:v1:"+string(b))
	if err != nil {
		return out, err
	}
	// All branches page narrow immutable member references first; enrich only the current page.
	member, join, body, predicate := "", "", "", "true"
	switch section {
	case "devices":
		member = "assets"
		join = `JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number LEFT JOIN cmdb.revision_member bm ON bm.tenant_id=rm.tenant_id AND bm.revision_id=rm.revision_id AND bm.section='bindings' AND bm.object_id=rm.object_id LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=bm.tenant_id AND mb.period_id=bm.bindings_ref LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id LEFT JOIN cmdb.product_model model ON model.model_id=mr.model_id`
		body = `to_jsonb(v)||jsonb_build_object('asset_id',v.ci_id,'device_role',v.attributes->>'device_role','model_revision_id',mb.model_revision_id,'manufacturer_id',model.manufacturer_id,'primary_serial',(SELECT CASE WHEN count(DISTINCT x.normalized_value)=1 THEN min(x.raw_value) ELSE NULL END FROM cmdb.revision_member er JOIN cmdb.external_ref x ON x.external_ref_id=er.external_refs_ref WHERE er.revision_id=rm.revision_id AND er.section='external_refs' AND x.ci_id=v.ci_id AND x.identifier_type='serial_number'),'model_name',model.model_name,'variant_name',(SELECT variant.name FROM cmdb.model_variant variant WHERE variant.variant_id=mr.variant_id),'locations',coalesce((SELECT jsonb_agg(jsonb_build_object('rack_id',pl.rack_id,'rack_name',rv.display_name,'u_start',pl.u_start,'u_height',pl.u_height,'fact_state',pl.fact_state)) FROM cmdb.revision_member pm JOIN cmdb.rack_placement_period pl ON pl.tenant_id=pm.tenant_id AND pl.period_id=pm.placements_ref JOIN cmdb.revision_member rrm ON rrm.revision_id=pm.revision_id AND rrm.section='assets' AND rrm.object_id=pl.rack_id JOIN cmdb.asset_version rv ON rv.tenant_id=rrm.tenant_id AND rv.ci_id=rrm.assets_ref AND rv.revision=rrm.version_number WHERE pm.revision_id=rm.revision_id AND pm.section='placements' AND pl.asset_id=rm.object_id),'[]'::jsonb),'source_details',v.attributes->'reviewed_import','project_assignments',coalesce((SELECT jsonb_agg(a.version_ref) FROM cmdb.revision_member a WHERE a.revision_id=rm.revision_id AND a.section='assignments' AND a.object_id=rm.object_id),'[]'::jsonb))`
		predicate = `rm.object_id=ANY($3) AND ($7='' OR strpos(lower(v.display_name),lower($7))>0 OR strpos(lower(v.ci_id::text),lower($7))>0 OR strpos(lower(coalesce(model.model_name,'')),lower($7))>0 OR EXISTS(SELECT 1 FROM cmdb.revision_member er JOIN cmdb.external_ref x ON x.external_ref_id=er.external_refs_ref WHERE er.revision_id=rm.revision_id AND er.section='external_refs' AND x.ci_id=v.ci_id AND strpos(lower(x.normalized_value),lower($7))>0))`
		if networkOnly {
			predicate += ` AND ` + fabricImplementationDevice
		}
	case "ports", "interfaces":
		x := revisionEngineeringQueries[section]
		member = x.section
		join = x.join
		body = x.body
		predicate = `p.owner_asset_id=ANY($3)`
	case "model_revisions":
		member = "models"
		join = `JOIN cmdb.model_revision m ON m.model_revision_id=rm.models_ref`
		body = revisionJSON
		predicate = `EXISTS(SELECT 1 FROM cmdb.revision_member b JOIN cmdb.model_binding_period mb ON mb.tenant_id=b.tenant_id AND mb.period_id=b.bindings_ref WHERE b.revision_id=rm.revision_id AND b.section='bindings' AND b.object_id=ANY($3) AND mb.model_revision_id=m.model_revision_id)`
	case "connections":
		x := revisionEngineeringQueries[section]
		member = x.section
		join = x.join
		body = x.body
		// Names are enriched only after paging, from the same immutable Revision.
		body += `||jsonb_build_object('owner_asset_a_id',p.owner_asset_a_id,'owner_asset_b_id',p.owner_asset_b_id,
   'asset_a_name',(SELECT v.display_name FROM cmdb.revision_member a JOIN cmdb.asset_version v ON v.tenant_id=a.tenant_id AND v.ci_id=a.assets_ref AND v.revision=a.version_number WHERE a.revision_id=rm.revision_id AND a.section='assets' AND a.object_id=p.owner_asset_a_id),
   'asset_b_name',(SELECT v.display_name FROM cmdb.revision_member a JOIN cmdb.asset_version v ON v.tenant_id=a.tenant_id AND v.ci_id=a.assets_ref AND v.revision=a.version_number WHERE a.revision_id=rm.revision_id AND a.section='assets' AND a.object_id=p.owner_asset_b_id),
   'endpoint_a_name',(SELECT coalesce(ep.name,ei.name) FROM cmdb.revision_member e LEFT JOIN cmdb.network_port_period ep ON ep.period_id=e.ports_ref AND ep.tenant_id=e.tenant_id LEFT JOIN cmdb.network_interface_period ei ON ei.period_id=e.interfaces_ref AND ei.tenant_id=e.tenant_id WHERE e.revision_id=rm.revision_id AND e.section IN('ports','interfaces') AND e.object_id=c.endpoint_a_id ORDER BY e.section DESC LIMIT 1),
   'endpoint_b_name',(SELECT coalesce(ep.name,ei.name) FROM cmdb.revision_member e LEFT JOIN cmdb.network_port_period ep ON ep.period_id=e.ports_ref AND ep.tenant_id=e.tenant_id LEFT JOIN cmdb.network_interface_period ei ON ei.period_id=e.interfaces_ref AND ei.tenant_id=e.tenant_id WHERE e.revision_id=rm.revision_id AND e.section IN('ports','interfaces') AND e.object_id=c.endpoint_b_id ORDER BY e.section DESC LIMIT 1))`

		endpointInScope := func(column, parameter string) string {
			return `EXISTS(SELECT 1 FROM cmdb.revision_member endpoint LEFT JOIN cmdb.network_port_period ep ON ep.tenant_id=endpoint.tenant_id AND ep.period_id=endpoint.ports_ref LEFT JOIN cmdb.network_interface_period ei ON ei.tenant_id=endpoint.tenant_id AND ei.period_id=endpoint.interfaces_ref WHERE endpoint.revision_id=rm.revision_id AND endpoint.section IN('ports','interfaces') AND endpoint.object_id=` + column + ` AND coalesce(ep.owner_asset_id,ei.owner_asset_id)=ANY(` + parameter + `))`
		}
		predicate = endpointInScope("c.endpoint_a_id", "$3") + " AND " + endpointInScope("c.endpoint_b_id", "$3")
		if len(selection) > 0 || restrict {
			predicate += " AND (" + endpointInScope("c.endpoint_a_id", "$8") + " OR " + endpointInScope("c.endpoint_b_id", "$8") + ")"
		}
	default:
		// These are explicit missing owner projections, not a successful empty result or live fallback.
		return out, failure(422, "FABRIC_SECTION_UNAVAILABLE", "This fixed-revision section is not implemented: "+section)
	}
	predicate += ` AND ($7::text IS NOT NULL)`
	args := []any{p.TenantID, revision, ids, member, after.ID, limit + 1, search}
	if section == "connections" && (len(selection) > 0 || restrict) {
		args = append(args, selection)
	}
	if list.Rack != "" {
		predicate += ` AND EXISTS(SELECT 1 FROM cmdb.revision_member pm
		 JOIN cmdb.rack_placement_period pl ON pl.tenant_id=pm.tenant_id AND pl.period_id=pm.placements_ref
		 JOIN cmdb.revision_member rrm ON rrm.tenant_id=pm.tenant_id AND rrm.revision_id=pm.revision_id
		   AND rrm.section='assets' AND rrm.object_id=pl.rack_id
		 JOIN cmdb.asset_version rv ON rv.tenant_id=rrm.tenant_id AND rv.ci_id=rrm.assets_ref AND rv.revision=rrm.version_number
		 WHERE pm.tenant_id=rm.tenant_id AND pm.revision_id=rm.revision_id AND pm.section='placements' AND pl.asset_id=rm.object_id
		   AND (pl.rack_id::text=lower($8) OR strpos(lower(rv.display_name),lower($8))>0))`
		args = append(args, list.Rack)
	}
	sortKey, sortOrder, afterKey := "''::text", "ASC", "version_ref>$5"
	if list.NameOrder != "" {
		sortKey = "lower(v.display_name)"
		position := "$" + strconv.Itoa(len(args)+1)
		order := ">"
		if list.NameOrder == "desc" {
			sortOrder, order = "DESC", "<"
		}
		afterKey = "($5='00000000-0000-0000-0000-000000000000'::uuid OR (sort_key,version_ref)" + order + "(" + position + "::text,$5))"
		args = append(args, after.Key)
	}
	query := `WITH eligible AS MATERIALIZED(SELECT rm.*,` + sortKey + ` AS sort_key FROM cmdb.revision_member rm ` + join +
		` WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section=$4 AND ` + predicate +
		`), page AS(SELECT * FROM eligible WHERE ` + afterKey + ` ORDER BY sort_key ` + sortOrder + `,version_ref ` + sortOrder +
		` LIMIT $6), enriched AS (SELECT rm.version_ref,rm.sort_key,` + body + ` AS body FROM page rm ` + join +
		`) SELECT totals.total,enriched.version_ref,enriched.sort_key,enriched.body FROM (SELECT count(*) AS total FROM eligible) totals
		  LEFT JOIN enriched ON true ORDER BY enriched.sort_key ` + sortOrder + `,enriched.version_ref ` + sortOrder
	rows, err := s.IAM.Pool.Query(ctx, query, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	items := []json.RawMessage{}
	var last uuid.UUID
	var lastKey string
	total := 0
	more := false
	for rows.Next() {
		var id *uuid.UUID
		var raw json.RawMessage
		var key *string
		if err = rows.Scan(&total, &id, &key, &raw); err != nil {
			return out, err
		}
		if id == nil {
			continue
		}
		if len(items) == limit {
			more = true
			break
		}
		var typed any
		switch section {
		case "devices":
			typed = &c.CmdbAsset{}
		case "model_revisions":
			typed = &c.CmdbModelRevision{}
		case "ports":
			typed = &c.CmdbPort{}
		case "interfaces":
			typed = &c.CmdbInterface{}
		case "connections":
			typed = &c.CmdbConnection{}
		}
		if err = json.Unmarshal(raw, typed); err != nil {
			return out, err
		}
		raw, err = json.Marshal(typed)
		if err != nil {
			return out, err
		}
		items = append(items, raw)
		last = *id
		lastKey = *key
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	var next *string
	if more {
		next = nextCatalogCursor(binding, lastKey, last)
	}
	raw, err := json.Marshal(map[string]any{"project_id": project, "deployment_id": dep, "kickoff_release_id": release, "cmdb_revision": m.CmdbRevision, "schema_version": "cmdb.consumer.v1", "generated_at": time.Now().UTC(), "source_snapshot_hash": m.CmdbRevision.SnapshotHash, "device_set_hash": hash, "ip_plan_revision_id": ip, "section": section, "items": items, "total": total, "has_more": more, "next_cursor": next})
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}
func sameID(a, b *uuid.UUID) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func (s *Service) FabricDeviceIDs(ctx context.Context, p iam.Principal, revision, release uuid.UUID, ip *uuid.UUID) ([]uuid.UUID, error) {
	m, err := s.ReadRevision(ctx, p, revision)
	if err != nil {
		return nil, err
	}
	if s.FabricRelease == nil {
		return nil, iam.Unavailable
	}
	ids, _, err := s.FabricRelease(ctx, p, m, release, ip)
	return ids, err
}
func (s *Service) FabricDevices(ctx context.Context, p iam.Principal, revision, release uuid.UUID, ip *uuid.UUID, ids []uuid.UUID) ([]c.CmdbAsset, error) {
	if p.ProjectID == nil || len(ids) == 0 || len(ids) > 200 {
		return nil, iam.Invalid
	}
	page, err := s.readFabricInput(ctx, p, *p.ProjectID, p.DeploymentID, revision, release, ip, "devices", "", 200, ids)
	if err != nil {
		return nil, err
	}
	typed, err := page.AsCmdbFabricDevicesPage()
	return typed.Items, err
}

// ValidateFabricPortIntents resolves immutable port membership through its owner.
func (s *Service) ValidateFabricPortIntents(ctx context.Context, p iam.Principal, revision, release uuid.UUID, ip *uuid.UUID, owners map[uuid.UUID]uuid.UUID) error {
	ids, err := s.FabricDeviceIDs(ctx, p, revision, release, ip)
	if err != nil {
		return err
	}
	allowed := map[uuid.UUID]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	ports := []uuid.UUID{}
	for port, owner := range owners {
		if !allowed[owner] {
			return iam.Denied
		}
		ports = append(ports, port)
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT rm.object_id,p.owner_asset_id FROM cmdb.revision_member rm JOIN cmdb.network_port_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.ports_ref WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='ports' AND rm.object_id=ANY($3)`, p.TenantID, revision, ports)
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var port, owner uuid.UUID
		if err = rows.Scan(&port, &owner); err != nil {
			return err
		}
		if owners[port] != owner {
			return failure(422, "PORT_OWNER_MISMATCH", "Intent port does not belong to the selected device")
		}
		seen[port] = true
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(seen) != len(owners) {
		return failure(422, "PORT_NOT_IN_INPUT", "Intent port is not captured in the fixed input revision")
	}
	return nil
}
