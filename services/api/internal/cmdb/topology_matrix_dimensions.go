package cmdb

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

type topologyMatrixScope struct {
	Unit        uuid.UUID
	Plane, Rail string
}

func topologyReadMatrixScope(r *http.Request) (topologyMatrixScope, error) {
	q := r.URL.Query()
	unit, err := queryUUID(r, "compute_unit_id")
	scope := topologyMatrixScope{unit, q.Get("plane"), q.Get("rail")}
	switch scope.Plane {
	case "", "A", "B", "compute":
	default:
		return scope, iam.Invalid
	}
	if len(scope.Rail) > 100 {
		return scope, iam.Invalid
	}
	return scope, err
}

func (m topologyMatrixScope) active() bool { return m != (topologyMatrixScope{}) }

func topologyEngineeringAxes(axes string) bool {
	switch axes {
	case "su_device", "su_plane", "rail_leaf", "rack_rack", "spine_core", "gpu_path", "fault_gpu":
		return true
	}
	return false
}

func topologyPathAxes(axes string) bool { return axes == "gpu_path" || axes == "fault_gpu" }

// Only the specialized matrix and explicitly dimension-filtered requests expand
// captured planning fields. Legacy reads still use the same narrow link index.
func topologyMatrixLinkSource(t topologyRead, engineering, path bool) (string, string) {
	base := topologyQueryCTE(t)
	if !engineering && !t.MatrixScope.active() {
		return base, "links"
	}
	rootedPath := path && t.Args[3] != uuid.Nil
	if rootedPath {
		base = strings.Replace(base, " AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR $4 IN (aa.ci_id,bb.ci_id,pa.rack_id,pb.rack_id))", "", 1)
	}
	scope := t.Context.ProjectId.String()
	if t.Context.DeploymentId != nil {
		scope += "/" + t.Context.DeploymentId.String()
	}
	scope = topologyLiteral(scope) + "::text"
	base += `, matrix_attributes AS MATERIALIZED (
 SELECT a.ci_id,a.display_name,a.asset_type,
  coalesce(v.attributes#>>'{reviewed_import,engineering,network.group}','') network_group,
  nullif(v.attributes#>>'{reviewed_import,engineering,network.compute_unit}','') unit_key,
  nullif(v.attributes#>>'{reviewed_import,engineering,network.compute_reference}','') reference_key,
  nullif(coalesce(v.attributes#>>'{reviewed_import,engineering,location.failure_domain}',v.attributes#>>'{reviewed_import,engineering,power.failure_domain}'),'') failure_domain,
  coalesce(v.attributes#>>'{reviewed_import,engineering,location.site}','') site
 FROM assets a JOIN cmdb.asset_version v ON v.tenant_id=a.tenant_id AND v.ci_id=a.ci_id AND v.revision=a.asset_revision
 ), matrix_unit_assets AS MATERIALIZED (
 SELECT a.*,md5(jsonb_build_array(` + scope + `,'su',a.network_group,a.unit_key)::text)::uuid unit_id
 FROM matrix_attributes a WHERE a.unit_key IS NOT NULL AND a.reference_key IS NOT NULL
 ), matrix_declared_units AS (
 SELECT DISTINCT network_group,unit_key,unit_id FROM matrix_unit_assets
 ), matrix_facts AS MATERIALIZED (
 SELECT l.*,coalesce(p.planning_network_group,'') matrix_group,p.planning_rail matrix_rail,p.planning_unit declared_unit,p.planning_line_rate_bps matrix_rate,
  CASE WHEN l.a_type IN('server','compute_tray') AND l.b_role='leaf' THEN 1
       WHEN l.b_type IN('server','compute_tray') AND l.a_role='leaf' THEN 2 END access_side,
  CASE WHEN l.a_type IN('server','compute_tray') THEN p.planning_endpoint_a_affinity->>'gpu_slot' END gpu_slot,
  nullif(p.planning_endpoint_a_affinity->>'nic_label','') gpu_nic,
  coalesce(l.planning_plane,CASE WHEN p.planning_rail IS NOT NULL OR p.planning_unit IS NOT NULL THEN 'compute' END) matrix_plane,
  coalesce(a.unit_id,b.unit_id,d.unit_id) matrix_unit_id,
  coalesce(a.unit_key,b.unit_key,d.unit_key) matrix_unit_key,
  d.unit_id declared_unit_id
 FROM links l JOIN cmdb.connection_period p ON p.tenant_id=l.tenant_id AND p.period_id=l.connection_period_id
 LEFT JOIN matrix_unit_assets a ON a.ci_id=l.owner_asset_a_id AND a.network_group=coalesce(p.planning_network_group,'')
 LEFT JOIN matrix_unit_assets b ON b.ci_id=l.owner_asset_b_id AND b.network_group=coalesce(p.planning_network_group,'')
 LEFT JOIN matrix_declared_units d ON d.network_group=coalesce(p.planning_network_group,'') AND d.unit_key=p.planning_unit
 ), matrix_leaf_spine AS MATERIALIZED (
 SELECT m.*,CASE WHEN a_role='leaf' THEN owner_asset_a_id ELSE owner_asset_b_id END leaf_id,
 CASE WHEN a_role='leaf' THEN owner_asset_b_id ELSE owner_asset_a_id END spine_id
 FROM matrix_facts m WHERE ((a_role='leaf' AND b_role='spine') OR (b_role='leaf' AND a_role='spine'))
 ), matrix_spine_core AS MATERIALIZED (
 SELECT m.*,CASE WHEN a_role='spine' THEN owner_asset_a_id ELSE owner_asset_b_id END spine_id,
 CASE WHEN a_role='spine' THEN owner_asset_b_id ELSE owner_asset_a_id END core_id
 FROM matrix_facts m WHERE
 ((a_role='spine' AND b_source_role IN('super_spine','compute_super_spine','core')) OR (b_role='spine' AND a_source_role IN('super_spine','compute_super_spine','core')))
 ), matrix_leaf_units AS (
 SELECT matrix_group,matrix_plane,leaf_id,min(declared_unit_id::text)::uuid unit_id
 FROM matrix_leaf_spine WHERE declared_unit_id IS NOT NULL AND integrity='complete'
 GROUP BY 1,2,3 HAVING count(DISTINCT declared_unit_id)=1
 ), matrix_evidence AS MATERIALIZED (
 SELECT f.*,coalesce(f.access_side IS NOT NULL AND f.matrix_unit_id IS NOT NULL
  AND (f.declared_unit_id<>f.matrix_unit_id OR u.unit_id<>f.matrix_unit_id),false) cross_unit
 FROM matrix_facts f LEFT JOIN matrix_leaf_units u ON u.matrix_group=f.matrix_group AND u.matrix_plane=f.matrix_plane
 AND u.leaf_id=CASE f.access_side WHEN 1 THEN f.owner_asset_b_id WHEN 2 THEN f.owner_asset_a_id END
 )`
	predicate := "true"
	if t.MatrixScope.Unit != uuid.Nil || rootedPath {
		where, peers := "true", "true"
		if t.MatrixScope.Unit != uuid.Nil {
			unit := topologyLiteral(t.MatrixScope.Unit.String()) + "::uuid"
			where = "(matrix_unit_id=" + unit + " OR declared_unit_id=" + unit + ")"
			peers = "(u.declared_unit_id IS NULL OR u.declared_unit_id=" + unit + ")"
		}
		if rootedPath {
			where += " AND $4 IN(owner_asset_a_id,owner_asset_b_id,a_rack,b_rack)"
		}
		base += `, matrix_scope_seeds AS MATERIALIZED (SELECT * FROM matrix_facts WHERE ` + where + `),
 matrix_su_leaves AS MATERIALIZED (
 SELECT DISTINCT matrix_group,matrix_plane,CASE access_side WHEN 1 THEN owner_asset_b_id ELSE owner_asset_a_id END leaf_id
 FROM matrix_scope_seeds WHERE access_side IS NOT NULL AND integrity='complete'
 ), matrix_su_uplinks AS MATERIALIZED (
 SELECT DISTINCT u.connection_id,u.matrix_group,u.matrix_plane,u.spine_id FROM matrix_leaf_spine u JOIN matrix_su_leaves l USING(matrix_group,matrix_plane,leaf_id)
 WHERE ` + peers + `
 ), matrix_su_connections AS (
 SELECT connection_id FROM matrix_scope_seeds
 UNION SELECT connection_id FROM matrix_su_uplinks
 UNION SELECT c.connection_id FROM matrix_spine_core c JOIN matrix_su_uplinks u USING(matrix_group,matrix_plane,spine_id)
 )`
		predicate += " AND f.connection_id IN(SELECT connection_id FROM matrix_su_connections)"
	}
	if t.MatrixScope.Plane != "" {
		predicate += " AND f.matrix_plane=" + topologyLiteral(t.MatrixScope.Plane)
	}
	if t.MatrixScope.Rail != "" {
		predicate += " AND f.matrix_rail=" + topologyLiteral(t.MatrixScope.Rail)
	}
	return base + `, matrix_scope AS MATERIALIZED(SELECT f.* FROM matrix_evidence f WHERE ` + predicate + `)`, "matrix_scope"
}

// All derived cells resolve to the original physical connection. GPU keys are
// stable planned slots in one asset, not observed GPU UUIDs.
func topologyEngineeringMatrixSQL(t topologyRead, axes string) string {
	switch axes {
	case "rack_rack":
		return `, matrix_dimensions AS (
 SELECT l.connection_id,least(l.a_rack,l.b_rack) row_id,greatest(l.a_rack,l.b_rack) column_id,
  NULL::text row_label,NULL::text column_label,NULL::uuid row_owner,NULL::uuid column_owner
 FROM matrix_scope l WHERE l.a_rack IS NOT NULL AND l.b_rack IS NOT NULL AND l.a_rack<>l.b_rack AND integrity='complete')`
	case "spine_core":
		return `, matrix_dimensions AS (
 SELECT l.connection_id,c.spine_id row_id,c.core_id column_id,NULL::text row_label,NULL::text column_label,
  c.spine_id row_owner,c.core_id column_owner FROM matrix_scope l JOIN matrix_spine_core c USING(connection_id) WHERE l.integrity='complete')`
	case "su_device":
		return `, matrix_dimensions AS (
 SELECT l.connection_id,u.unit_id row_id,concat_ws(' · ',nullif(u.network_group,''),u.unit_key) row_label,a.ci_id column_id,NULL::text column_label,NULL::uuid row_owner,a.ci_id column_owner
 FROM matrix_scope l CROSS JOIN LATERAL (VALUES (l.owner_asset_a_id),(l.owner_asset_b_id)) ep(id)
 JOIN matrix_unit_assets u ON u.ci_id=ep.id JOIN assets a ON a.ci_id=ep.id
 WHERE l.integrity='complete')`
	case "su_plane":
		fallback := "NULL::uuid"
		if t.MatrixScope.Unit != uuid.Nil {
			fallback = topologyLiteral(t.MatrixScope.Unit.String()) + "::uuid"
		}
		return `, matrix_dimensions AS (
 SELECT l.connection_id,u.unit_id row_id,concat_ws(' · ',nullif(u.network_group,''),u.unit_key) row_label,
 md5(jsonb_build_array(l.matrix_group,l.matrix_plane)::text)::uuid column_id,
 concat_ws(' · ',nullif(l.matrix_group,''),l.matrix_plane) column_label,NULL::uuid row_owner,NULL::uuid column_owner
 FROM matrix_scope l JOIN matrix_declared_units u
 ON u.unit_id=coalesce(l.matrix_unit_id,` + fallback + `)
 WHERE l.matrix_plane IS NOT NULL AND l.integrity='complete')`
	case "rail_leaf":
		return `, matrix_dimensions AS (
 SELECT l.connection_id,md5(jsonb_build_array(l.matrix_group,l.matrix_plane,l.matrix_rail)::text)::uuid row_id,
 concat_ws(' · ',nullif(l.matrix_group,''),l.matrix_plane,l.matrix_rail) row_label,
 CASE l.access_side WHEN 1 THEN l.owner_asset_b_id WHEN 2 THEN l.owner_asset_a_id END column_id,
 NULL::text column_label,NULL::uuid row_owner,CASE l.access_side WHEN 1 THEN l.owner_asset_b_id WHEN 2 THEN l.owner_asset_a_id END column_owner
 FROM matrix_scope l WHERE l.matrix_rail IS NOT NULL AND l.access_side IS NOT NULL AND l.integrity='complete')`
	case "gpu_path":
		return topologyGPUMatrixPaths + `, matrix_dimensions AS (
 SELECT connection_id,gpu_id row_id,gpu_label row_label,switch_id column_id,NULL::text column_label,gpu_owner row_owner,switch_id column_owner
 FROM matrix_gpu_paths)`
	case "fault_gpu":
		return topologyGPUMatrixPaths + `, matrix_dimensions AS (
 SELECT e.access_connection_id connection_id,f.id row_id,f.label row_label,e.gpu_id column_id,e.gpu_label column_label,f.owner row_owner,e.gpu_owner column_owner
 FROM matrix_gpu_paths e JOIN assets sw ON sw.ci_id=e.switch_id LEFT JOIN asset_locations pl ON pl.asset_id=e.switch_id
 LEFT JOIN matrix_attributes r ON r.ci_id=pl.rack_id
 CROSS JOIN LATERAL (
 VALUES (e.switch_id,sw.display_name,e.switch_id),
 (r.ci_id,r.display_name,NULL::uuid),
 (CASE WHEN r.failure_domain IS NOT NULL THEN md5(jsonb_build_array(r.site,r.failure_domain)::text)::uuid END,
  concat_ws(' / ',nullif(r.site,''),r.failure_domain),NULL::uuid)
 ) f(id,label,owner) WHERE f.id IS NOT NULL
 UNION
 SELECT l.access_connection_id,md5(jsonb_build_array(l.gpu_owner,'nic',l.gpu_nic)::text)::uuid,
  l.gpu_owner_name||' / '||l.gpu_nic,l.gpu_id,l.gpu_label,l.gpu_owner,l.gpu_owner
 FROM matrix_gpu_identified l WHERE l.integrity='complete' AND l.gpu_nic IS NOT NULL)`
	}
	return ""
}

// Three explicit switch tiers only. Shared uplinks are candidates on the same
// registered group/plane, never an inference about actual packet forwarding.
const topologyGPUMatrixPaths = `, matrix_gpu_identified AS MATERIALIZED (
 SELECT connection_id access_connection_id,connection_id,owner_asset_a_id gpu_owner,owner_asset_b_id switch_id,
 md5(jsonb_build_array(owner_asset_a_id,gpu_slot)::text)::uuid gpu_id,
 a_name||' / GPU '||gpu_slot gpu_label,a_name gpu_owner_name,gpu_nic,matrix_group,matrix_plane,integrity
 FROM matrix_scope WHERE access_side=1 AND gpu_slot IS NOT NULL AND matrix_plane IS NOT NULL
 ), matrix_gpu_access AS MATERIALIZED (
 SELECT access_connection_id,connection_id,gpu_owner,switch_id,gpu_id,gpu_label,matrix_group,matrix_plane
 FROM matrix_gpu_identified WHERE integrity='complete'
 ), matrix_gpu_uplinks AS MATERIALIZED (
 SELECT a.access_connection_id,s.connection_id,a.gpu_owner,s.spine_id switch_id,a.gpu_id,a.gpu_label,a.matrix_group,a.matrix_plane
 FROM matrix_gpu_access a JOIN matrix_leaf_spine s ON s.leaf_id=a.switch_id AND s.matrix_group=a.matrix_group AND s.matrix_plane=a.matrix_plane
 JOIN matrix_scope l ON l.connection_id=s.connection_id AND l.integrity='complete'
 ), matrix_gpu_paths AS (
 SELECT access_connection_id,connection_id,gpu_owner,switch_id,gpu_id,gpu_label FROM matrix_gpu_access
 UNION SELECT access_connection_id,connection_id,gpu_owner,switch_id,gpu_id,gpu_label FROM matrix_gpu_uplinks
 UNION SELECT a.access_connection_id,c.connection_id,a.gpu_owner,c.core_id,a.gpu_id,a.gpu_label
 FROM matrix_gpu_uplinks a JOIN matrix_spine_core c ON c.spine_id=a.switch_id AND c.matrix_group=a.matrix_group AND c.matrix_plane=a.matrix_plane
 JOIN matrix_scope l ON l.connection_id=c.connection_id AND l.integrity='complete'
 )`

func topologyEngineeringAxisSQL(t topologyRead, axes string, row bool) string {
	side := "column"
	if row {
		side = "row"
	}
	kind := "asset"
	switch axes {
	case "su_device":
		if row {
			kind = "su"
		}
	case "su_plane":
		kind = "plane"
		if row {
			kind = "su"
		}
	case "rail_leaf":
		if row {
			kind = "rail"
		}
	case "rack_rack":
		kind = "rack"
	case "gpu_path":
		if row {
			kind = "gpu"
		}
	case "fault_gpu":
		kind = "gpu"
		if row {
			kind = "fault_domain"
		}
	}
	base := `SELECT DISTINCT ` + side + `_id id,` + side + `_label label,` + side + `_owner owner FROM matrix_members`
	if axes == "su_device" && t.MatrixScope.Plane == "" && t.MatrixScope.Rail == "" {
		scope := ""
		if t.MatrixScope.Unit != uuid.Nil {
			scope = " AND u.unit_id=" + topologyLiteral(t.MatrixScope.Unit.String()) + "::uuid"
		}
		if row {
			base += ` UNION SELECT u.unit_id,concat_ws(' · ',nullif(u.network_group,''),u.unit_key),NULL::uuid FROM matrix_unit_assets u JOIN scoped_assets a USING(ci_id) WHERE true` + scope
		} else {
			base += ` UNION SELECT u.ci_id,NULL::text,u.ci_id FROM matrix_unit_assets u JOIN scoped_assets a USING(ci_id) WHERE true` + scope
		}
	}
	if axes == "gpu_path" && row {
		base += ` UNION SELECT gpu_id,gpu_label,gpu_owner FROM matrix_gpu_identified`
	}
	return `SELECT d.id,coalesce(d.label,a.display_name,r.display_name) label,` + topologyLiteral(kind) + `::text kind,nullif(a.role,'') role,d.owner owner_asset_id,a.display_name owner_name,
 pl.rack_id,pl.u_start,rp.display_name rack_name FROM (` + base + `) d
 LEFT JOIN assets a ON a.ci_id=d.owner LEFT JOIN assets r ON r.ci_id=d.id AND r.asset_type='rack'
 LEFT JOIN asset_locations pl ON pl.asset_id=d.owner LEFT JOIN assets rp ON rp.ci_id=pl.rack_id`
}

const topologyMatrixPortCounts = `, matrix_port_ends AS (
 SELECT owner_asset_a_id asset_id,physical_port_a_id port_id FROM MATRIX_SOURCE WHERE integrity='complete'
 UNION SELECT owner_asset_b_id,physical_port_b_id FROM MATRIX_SOURCE WHERE integrity='complete'
 ), matrix_active_ports AS (
 SELECT asset_id,count(*) n FROM matrix_port_ends GROUP BY asset_id
 ), matrix_registered_ports AS (
 SELECT owner_asset_id,count(*) n FROM ports GROUP BY owner_asset_id
 )`

const topologyMatrixPlaneStatsSQL = `, matrix_plane_links AS MATERIALIZED (
 SELECT * FROM matrix_scope WHERE matrix_plane IS NOT NULL
 ), matrix_planes AS (
 SELECT matrix_group,matrix_plane,count(*) connections,count(*) FILTER(WHERE integrity='complete') complete,
 count(*) FILTER(WHERE access_side IS NOT NULL AND matrix_rail IS NULL) unassigned_rail_access,
 count(*) FILTER(WHERE cross_unit) cross_unit_access
 FROM matrix_plane_links GROUP BY 1,2
 ), matrix_access_ports AS (
 SELECT matrix_group,matrix_plane,count(DISTINCT CASE access_side WHEN 1 THEN physical_port_a_id WHEN 2 THEN physical_port_b_id END) n
 FROM matrix_plane_links WHERE integrity='complete' AND access_side IS NOT NULL GROUP BY 1,2
 ), matrix_switch_ends AS (
 SELECT matrix_group,matrix_plane,physical_port_a_id port FROM matrix_plane_links WHERE integrity='complete' AND a_type='switch'
 UNION SELECT matrix_group,matrix_plane,physical_port_b_id FROM matrix_plane_links WHERE integrity='complete' AND b_type='switch'
 ), matrix_switch_ports AS (
 SELECT matrix_group,matrix_plane,count(*) n FROM matrix_switch_ends GROUP BY 1,2
 )`

const topologyMatrixPlaneStatsBody = `coalesce((SELECT jsonb_agg(jsonb_build_object(
 'network_group',p.matrix_group,'plane',p.matrix_plane,'connections',p.connections,'complete',p.complete,
 'access_ports',coalesce(a.n,0),'switch_ports',coalesce(s.n,0),
 'unassigned_rail_access',p.unassigned_rail_access,'cross_unit_access',p.cross_unit_access)
 ORDER BY p.matrix_group,p.matrix_plane) FROM matrix_planes p
 LEFT JOIN matrix_access_ports a USING(matrix_group,matrix_plane) LEFT JOIN matrix_switch_ports s USING(matrix_group,matrix_plane)),'[]')`

func topologyMatrixScopeUnitAsset(t topologyRead) string {
	if t.MatrixScope.Unit == uuid.Nil || t.MatrixScope.Plane != "" || t.MatrixScope.Rail != "" {
		return ""
	}
	return " OR a.ci_id IN(SELECT ci_id FROM matrix_unit_assets WHERE unit_id=" + topologyLiteral(t.MatrixScope.Unit.String()) + "::uuid)"
}
