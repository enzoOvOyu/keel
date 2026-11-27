package cmdb

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// Membership joins asset versions and typed periods already sealed by the CMDB
// revision. Identifiers are scoped to the engineering workspace and remain
// stable across captures of the same unit or plane.
const computeFixedAssets = `fixed_assets AS NOT MATERIALIZED (
  SELECT v.tenant_id,v.ci_id,v.display_name,v.asset_type,v.parent_asset_id,` + capturedDeviceRole + ` AS role,
         coalesce(v.attributes#>'{reviewed_import,engineering}','{}'::jsonb) eng
  FROM cmdb.revision_member m
  JOIN cmdb.asset_version v ON v.tenant_id=m.tenant_id AND v.ci_id=m.assets_ref AND v.revision=m.version_number
  WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='assets' AND v.fact_state='planned'
), fixed_members AS NOT MATERIALIZED (
  SELECT fixed_assets.*,
         coalesce(eng->>'network.group','') AS network_group,
         eng->>'network.compute_unit' AS unit_key,
         nullif(eng->>'network.compute_cluster','') AS cluster_key,
         eng->>'network.compute_reference' AS reference_id,
         nullif(eng->>'network.compute_pod','') AS compute_pod,
         md5(jsonb_build_array($5::text,'su',coalesce(eng->>'network.group',''),eng->>'network.compute_unit')::text)::uuid AS unit_id,
         CASE WHEN eng->>'network.compute_gpu_count' ~ '^[0-9]{1,8}$' THEN (eng->>'network.compute_gpu_count')::integer END AS gpu_count,
         CASE WHEN eng->>'network.compute_reference_nodes' ~ '^[1-9][0-9]{0,7}$' THEN (eng->>'network.compute_reference_nodes')::integer END AS reference_nodes
  FROM fixed_assets
  WHERE nullif(eng->>'network.compute_unit','') IS NOT NULL
    AND nullif(eng->>'network.compute_reference','') IS NOT NULL
)`

const computeUnitsSQL = `WITH ` + computeFixedAssets + `
SELECT unit_id,jsonb_strip_nulls(jsonb_build_object(
  'unit_id',unit_id,'unit_key',unit_key,
  'cluster_key',CASE WHEN min(cluster_key)=max(cluster_key) THEN min(cluster_key) END,'cluster_id',CASE WHEN min(cluster_key)=max(cluster_key) THEN md5(jsonb_build_array($5::text,'cluster',min(cluster_key))::text)::uuid END,'network_group',network_group,'reference_id',reference_id,
  'compute_pod',min(compute_pod),'reference_nodes',max(reference_nodes),
  'node_count',count(*) FILTER (WHERE asset_type IN ('server','rack_scale_system')),
  'tray_count',count(*) FILTER (WHERE asset_type='compute_tray'),
  'gpu_count',CASE WHEN count(*) FILTER (WHERE asset_type IN ('server','rack_scale_system')) =
    count(gpu_count) FILTER (WHERE asset_type IN ('server','rack_scale_system'))
    THEN sum(gpu_count) FILTER (WHERE asset_type IN ('server','rack_scale_system')) END))
FROM fixed_members WHERE unit_id>$3
GROUP BY unit_id,unit_key,network_group,reference_id ORDER BY unit_id LIMIT $4`

// Retain placements even for earlier snapshots that predate explicit rack
// resource keys. For assemblies and site PDUs, a declared rack resource key
// links to a single fixed rack with no made-up U positions.
const computeFixedFacility = `fixed_racks AS MATERIALIZED (
    SELECT ci_id,display_name,eng FROM fixed_assets WHERE asset_type='rack'
  ), fixed_placements AS MATERIALIZED (
    SELECT DISTINCT ON (p.asset_id) p.asset_id,p.placement_id,p.rack_id,p.u_start,p.u_height,p.mounting_face
    FROM cmdb.rack_placement_period p JOIN cmdb.revision_member pm
      ON pm.tenant_id=p.tenant_id AND pm.revision_id=$2 AND pm.section='placements' AND pm.placements_ref=p.period_id
    WHERE p.tenant_id=$1 AND p.fact_state='planned'
    ORDER BY p.asset_id,p.period_id
  )`

const computeLocation = `LEFT JOIN fixed_placements placement ON placement.asset_id=d.ci_id
  LEFT JOIN LATERAL (
    SELECT f.ci_id,f.display_name,f.eng FROM fixed_racks f
    WHERE (f.ci_id=placement.rack_id OR placement.rack_id IS NULL
       AND (f.ci_id=d.parent_asset_id OR f.eng->>'location.rack_resource_key'=d.eng->>'location.rack_resource_key'))
    ORDER BY f.ci_id LIMIT 1
  ) rack ON true`

const computeMembersSQL = `WITH ` + computeFixedAssets + `, ` + computeFixedFacility + `,
fixed_pdus AS MATERIALIZED (SELECT ci_id,parent_asset_id,eng FROM fixed_assets WHERE asset_type='pdu'),
page AS MATERIALIZED (
  SELECT * FROM fixed_members WHERE ci_id>$3
    AND ($6::uuid IS NULL OR ci_id=$6) AND ($7::uuid IS NULL OR unit_id=$7)
  ORDER BY ci_id LIMIT $4
)
SELECT d.ci_id,jsonb_strip_nulls(jsonb_build_object(
  'asset_id',d.ci_id,'parent_asset_id',d.parent_asset_id,'unit_id',d.unit_id,
  'display_name',d.display_name,'asset_type',d.asset_type,'platform',d.eng->>'network.compute_platform',
  'model_revision_id',binding.model_revision_id,'gpu_count',d.gpu_count,
  'planning_power_w',CASE WHEN d.eng->>'power.planned_device_w' ~ '^[0-9]+(\.[0-9]+)?$'
     THEN (d.eng->>'power.planned_device_w')::numeric END,
  'power_basis',d.eng->>'power.planned_device_basis',
  'facility',jsonb_build_object('rack_id',coalesce(placement.rack_id,rack.ci_id),'rack_name',rack.display_name,
    'placement_id',placement.placement_id,'u_start',placement.u_start,'u_height',placement.u_height,
    'mounting_face',placement.mounting_face,'rack_failure_domain',nullif(rack.eng->>'location.failure_domain',''),
    'power_zones',coalesce((SELECT jsonb_agg(value ORDER BY value) FROM jsonb_each_text(rack.eng) WHERE key='facility.power.'||value),'[]'),
    'cooling_zones',coalesce((SELECT jsonb_agg(value ORDER BY value) FROM jsonb_each_text(rack.eng) WHERE key='facility.liquid_cooling.'||value),'[]'),
    'pdu_asset_ids',coalesce((SELECT jsonb_agg(pdu.ci_id ORDER BY pdu.ci_id)
        FROM fixed_pdus pdu WHERE pdu.parent_asset_id=rack.ci_id
          OR pdu.eng->>'location.rack_resource_key'=rack.eng->>'location.rack_resource_key'),'[]'))))
FROM page d
` + computeLocation + `
LEFT JOIN cmdb.revision_member bm ON bm.tenant_id=d.tenant_id AND bm.revision_id=$2 AND bm.section='bindings' AND bm.object_id=d.ci_id
LEFT JOIN cmdb.model_binding_period binding ON binding.tenant_id=bm.tenant_id AND binding.period_id=bm.bindings_ref
ORDER BY d.ci_id`

const computeFixedLinks = `fixed_links AS NOT MATERIALIZED (
  SELECT rm.version_ref,p.owner_asset_a_id AS a,p.owner_asset_b_id AS b,
         coalesce(p.planning_network_group,'') AS network_group,
         coalesce(p.planning_plane,'compute') AS plane,p.planning_rail AS rail,
         p.planning_endpoint_a_affinity->>'nic_label' AS nic
  FROM cmdb.revision_member rm JOIN cmdb.connection_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.connections_ref
  WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='connections' AND p.fact_state='planned'
    AND (p.planning_plane IN ('A','B','compute') OR p.planning_rail IS NOT NULL OR p.planning_unit IS NOT NULL)
)`

const computePlanesSQL = `WITH ` + computeFixedAssets + `, ` + computeFixedLinks + `, ` + computeFixedFacility + `,
links AS MATERIALIZED (SELECT * FROM fixed_links),
planes AS (
  SELECT network_group,plane,count(*) connection_count,
         md5(jsonb_build_array($5::text,'plane',network_group,plane)::text)::uuid plane_id
  FROM links GROUP BY network_group,plane
), switches AS MATERIALIZED (
  SELECT distinct l.network_group,l.plane,ep.ci_id
  FROM links l CROSS JOIN LATERAL (VALUES (l.a),(l.b)) ep(ci_id)
  JOIN fixed_assets d ON d.ci_id=ep.ci_id WHERE d.asset_type='switch'
), switch_location AS MATERIALIZED (
  SELECT m.network_group,m.plane,d.ci_id,coalesce(placement.rack_id,rack.ci_id) rack_id,
    nullif(coalesce(rack.eng->>'location.failure_domain',rack.eng->>'power.failure_domain'),'') domain
  FROM switches m JOIN fixed_assets d ON d.ci_id=m.ci_id
  ` + computeLocation + `
), shared_resources AS (
  SELECT l.network_group,l.plane,l.ci_id,l.domain,l.rack_id,
    EXISTS(SELECT 1 FROM switch_location x WHERE x.network_group=l.network_group AND x.plane<>l.plane
        AND l.plane IN ('A','B') AND x.plane IN ('A','B') AND x.ci_id=l.ci_id) shared_switch,
    EXISTS(SELECT 1 FROM switch_location x WHERE x.network_group=l.network_group AND x.plane<>l.plane
        AND l.plane IN ('A','B') AND x.plane IN ('A','B') AND x.rack_id=l.rack_id) shared_rack,
    EXISTS(SELECT 1 FROM switch_location x WHERE x.network_group=l.network_group AND x.plane<>l.plane
        AND l.plane IN ('A','B') AND x.plane IN ('A','B') AND x.domain=l.domain) shared_domain
  FROM switch_location l
), counts AS (
  SELECT network_group,plane,count(*) switch_count,count(*) FILTER (WHERE domain IS NULL) unknown_domain_switch_count,
    count(DISTINCT ci_id) FILTER (WHERE shared_switch) shared_switch_count,
    count(DISTINCT rack_id) FILTER (WHERE shared_rack) shared_rack_count,
    count(DISTINCT domain) FILTER (WHERE shared_domain) shared_domain_count
  FROM shared_resources GROUP BY network_group,plane
), nic_members AS (
  SELECT l.network_group,l.a,l.nic
  FROM links l JOIN fixed_members d ON d.ci_id=l.a
  WHERE l.plane IN ('A','B') AND l.nic IS NOT NULL
  GROUP BY 1,2,3 HAVING count(DISTINCT l.plane)=2
), shared_nics AS (
  SELECT network_group,count(*) n FROM nic_members GROUP BY network_group
)
SELECT p.plane_id,jsonb_build_object(
   'plane_id',p.plane_id,'plane',p.plane,'network_group',p.network_group,'connection_count',p.connection_count,
   'switch_count',coalesce(c.switch_count,0),'shared_host_nic_count',CASE WHEN p.plane IN ('A','B') THEN coalesce(n.n,0) ELSE 0 END,
   'shared_switch_count',coalesce(c.shared_switch_count,0),
   'shared_rack_count',coalesce(c.shared_rack_count,0),'shared_domain_count',coalesce(c.shared_domain_count,0),
   'unknown_domain_switch_count',coalesce(c.unknown_domain_switch_count,0),
   'isolation',CASE WHEN p.plane='compute' THEN 'single_plane'
      WHEN coalesce(c.shared_switch_count+c.shared_rack_count+c.shared_domain_count,0)>0 OR coalesce(n.n,0)>0 THEN 'shared'
      WHEN coalesce(c.switch_count,0)=0 OR c.unknown_domain_switch_count>0 OR NOT EXISTS (
         SELECT 1 FROM counts other WHERE other.network_group=p.network_group AND other.plane IN ('A','B')
            AND other.plane<>p.plane AND other.switch_count>0 AND other.unknown_domain_switch_count=0
      ) THEN 'incomplete' ELSE 'separate_registered_switch_domains' END)
FROM planes p LEFT JOIN counts c USING(network_group,plane) LEFT JOIN shared_nics n USING(network_group)
WHERE p.plane_id>$3 ORDER BY p.plane_id LIMIT $4`

var computeTraceSQL = `WITH ` + computeFixedAssets + `, ` + computeFixedLinks + `,
incident AS (
   SELECT l.*,l.b AS leaf FROM fixed_links l WHERE l.a=$6
   UNION ALL SELECT l.*,l.a FROM fixed_links l WHERE l.b=$6
), access AS MATERIALIZED (
   SELECT l.* FROM incident l JOIN fixed_assets d ON d.ci_id=l.leaf AND d.role IN ('leaf','compute_leaf')
   WHERE EXISTS (SELECT 1 FROM fixed_assets host WHERE host.ci_id=$6 AND host.asset_type IN ('server','compute_tray'))
), leaf_peers AS MATERIALIZED (
   SELECT DISTINCT leaf,network_group,plane FROM access
), leaf_links AS (
   SELECT l.*,l.b AS spine FROM leaf_peers h JOIN fixed_links l ON l.a=h.leaf AND l.network_group=h.network_group AND l.plane=h.plane
   UNION ALL SELECT l.*,l.a FROM leaf_peers h JOIN fixed_links l ON l.b=h.leaf AND l.network_group=h.network_group AND l.plane=h.plane
), uplinks AS MATERIALIZED (
   SELECT l.* FROM leaf_links l JOIN fixed_assets d ON d.ci_id=l.spine AND d.role IN ('spine','compute_spine')
), spine_peers AS MATERIALIZED (
   SELECT DISTINCT spine,network_group,plane FROM uplinks
), core_links AS (
   SELECT l.*,l.b AS core FROM spine_peers h JOIN fixed_links l ON l.a=h.spine AND l.network_group=h.network_group AND l.plane=h.plane
   UNION ALL SELECT l.*,l.a FROM spine_peers h JOIN fixed_links l ON l.b=h.spine AND l.network_group=h.network_group AND l.plane=h.plane
), hops AS (
   SELECT version_ref,network_group,plane,'access' hop FROM access
   UNION SELECT version_ref,network_group,plane,'leaf_spine' FROM uplinks
   UNION SELECT l.version_ref,l.network_group,l.plane,'spine_core' FROM core_links l
   JOIN fixed_assets d ON d.ci_id=l.core AND d.role IN ('super_spine','compute_super_spine')
), page AS MATERIALIZED (
   SELECT * FROM hops WHERE version_ref>$3 ORDER BY version_ref LIMIT $4
)
SELECT page.version_ref,(CASE WHEN cable.length_mm IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('cable_length_mm',cable.length_mm) END)||jsonb_build_object('hop',page.hop,
  'plane_id',md5(jsonb_build_array($5::text,'plane',page.network_group,page.plane)::text)::uuid,
  'connection',` + namedConnectionsBody() + `)
FROM page JOIN cmdb.revision_member rm ON rm.tenant_id=$1 AND rm.revision_id=$2
  AND rm.section='connections' AND rm.version_ref=page.version_ref
` + revisionEngineeringQueries["connections"].join + `
LEFT JOIN cmdb.revision_member cm ON cm.tenant_id=rm.tenant_id AND cm.revision_id=rm.revision_id AND cm.section='cables' AND cm.object_id=p.cable_id
LEFT JOIN cmdb.cable_period cable ON cable.tenant_id=cm.tenant_id AND cable.period_id=cm.cables_ref AND cable.fact_state=p.fact_state
ORDER BY page.version_ref`

func (s *Service) revisionCompute(w http.ResponseWriter, r *http.Request, manifest c.CmdbRevisionManifest, section string, asset uuid.UUID) error {
	id := manifest.CmdbRevision.RevisionId
	unit, err := queryUUID(r, "compute_unit_id")
	if err != nil || (unit != uuid.Nil && section != "compute_members") ||
		r.URL.Query().Get("fabric_delivery_id") != "" || r.URL.Query().Get("provision_delivery_id") != "" {
		return iam.Invalid
	}
	key := "compute:" + id.String() + ":" + manifest.CmdbRevision.SnapshotHash + ":" + section + ":" + asset.String() + ":" + unit.String() + ":" + r.URL.Query().Get("limit")
	cursor, binding, limit, err := catalogCursor(r, key)
	if err != nil {
		return err
	}
	scope := manifest.ProjectId.String()
	if manifest.DeploymentId != nil {
		scope += "/" + manifest.DeploymentId.String()
	}
	args := []any{iam.Current(r).TenantID, id, cursor.ID, limit + 1, scope}
	var query string
	switch section {
	case "compute_units", "compute_planes", "planning_fabrics":
		if asset != uuid.Nil {
			return iam.Invalid
		}
		query = computeUnitsSQL
		if section == "compute_planes" {
			query = computePlanesSQL
		} else if section == "planning_fabrics" {
			query = planningFabricsSQL
		}
	case "planning_rack_resources":
		query = planningRackResourcesSQL
		args = append(args, optionalComputeID(asset))
	case "compute_members":
		query = computeMembersSQL
		args = append(args, optionalComputeID(asset), optionalComputeID(unit))
	case "compute_trace":
		if asset == uuid.Nil {
			return iam.Invalid
		}
		query = computeTraceSQL
		args = append(args, asset)
	default:
		return iam.Invalid
	}
	rows, err := s.IAM.Pool.Query(r.Context(), query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []any{}
	var last uuid.UUID
	var next *string
	for rows.Next() {
		var ref uuid.UUID
		var raw json.RawMessage
		if err = rows.Scan(&ref, &raw); err != nil {
			return err
		}
		if len(items) == limit {
			next = nextCatalogCursor(binding, strconv.Itoa(limit), last)
			break
		}
		if section == "compute_trace" {
			var link c.CmdbPlanningComputeTraceLink
			if err = json.Unmarshal(raw, &link); err != nil {
				return err
			}
			items = append(items, link)
		} else {
			items = append(items, raw)
		}
		last = ref
	}
	if err = rows.Err(); err != nil {
		return err
	}
	w.Header().Set("ETag", `"`+manifest.CmdbRevision.SnapshotHash+`"`)
	iam.JSON(w, 200, map[string]any{"cmdb_revision": manifest.CmdbRevision, "section": section, "items": items, "has_more": next != nil, "next_cursor": next})
	return nil
}

func optionalComputeID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}
