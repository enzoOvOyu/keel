package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
)

// All totals derive from one authorized asset set and one statement snapshot.
// Neither pagination nor template quantities determine actual inventory counts.
func (s *Service) projectOverview(w http.ResponseWriter, r *http.Request) error {
	project, err := uuid.Parse(r.URL.Query().Get("project_id"))
	if err != nil || project == uuid.Nil {
		return iam.Invalid
	}
	principal := iam.Current(r)
	deployment := principal.DeploymentID
	if raw := r.URL.Query().Get("deployment_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return iam.Invalid
		}
		if deployment != nil && *deployment != id {
			return iam.Denied
		}
		deployment = &id
	}
	if err = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, principal, project, deployment, "cmdb.assets.read", false); err != nil {
		return err
	}
	scope, err := s.scope(r, "cmdb.assets.read")
	if err != nil {
		return err
	}
	var raw []byte
	err = s.IAM.Pool.QueryRow(r.Context(), projectOverviewSQL, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, project, deployment).Scan(&raw)
	if err != nil {
		return err
	}
	var result contract.CmdbProjectOverview
	if err = json.Unmarshal(raw, &result); err != nil {
		return err
	}
	iam.JSON(w, 200, result)
	return nil
}

const projectOverviewSQL = `WITH project_ids AS MATERIALIZED (
 SELECT DISTINCT pa.ci_id FROM cmdb.project_ci_assignment pa WHERE pa.tenant_id=$1 AND pa.project_id=$6 AND ($7::uuid IS NULL OR pa.deployment_id=$7) AND pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> now()
 UNION
 SELECT pa.ci_id FROM cmdb.pending_asset_access pa WHERE pa.tenant_id=$1 AND pa.authorization_project_id=$6 AND ($7::uuid IS NULL OR pa.authorization_deployment_id=$7) AND pa.creator_id=$2 AND pa.consumed_at IS NULL
), scoped AS MATERIALIZED (
 SELECT c.ci_id,a.asset_type,a.fact_state,b.model_revision_id,m.model_id,m.model_name
 FROM project_ids p JOIN cmdb.ci c ON c.ci_id=p.ci_id AND c.tenant_id=$1 JOIN cmdb.asset a ON a.ci_id=c.ci_id AND a.tenant_id=c.tenant_id
 LEFT JOIN cmdb.model_binding_period b ON b.tenant_id=c.tenant_id AND b.asset_id=c.ci_id AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> now()
 LEFT JOIN cmdb.model_revision r ON r.model_revision_id=b.model_revision_id LEFT JOIN cmdb.product_model m ON m.model_id=r.model_id
 WHERE ` + directVisibleCI + `
), serials AS MATERIALIZED (
 SELECT er.ci_id,count(DISTINCT er.normalized_value) n FROM scoped s JOIN cmdb.external_ref er ON er.ci_id=s.ci_id AND er.tenant_id=$1
 WHERE s.asset_type<>'cable' AND er.identifier_type='serial_number' AND er.recorded_to IS NULL AND tstzrange(er.valid_from,er.valid_to,'[)') @> now() GROUP BY er.ci_id
), located AS MATERIALIZED (
 SELECT DISTINCT rp.asset_id FROM scoped s JOIN cmdb.rack_placement_period rp ON rp.asset_id=s.ci_id AND rp.tenant_id=$1
 WHERE rp.recorded_to IS NULL AND tstzrange(rp.valid_from,rp.valid_to,'[)') @> now()
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=rp.rack_id AND c.tenant_id=$1 AND ` + directVisibleCI + `)
), type_counts AS (SELECT asset_type,count(*) count FROM scoped GROUP BY asset_type),
 fact_counts AS (SELECT fact_state,count(*) count FROM scoped GROUP BY fact_state),
 models AS (SELECT model_id,model_name,count(*) count FROM scoped WHERE asset_type<>'cable' AND model_id IS NOT NULL GROUP BY model_id,model_name ORDER BY count(*) DESC,model_name COLLATE "C",model_id LIMIT 5),
 coverage AS (SELECT count(*) FILTER(WHERE asset_type<>'cable') model_eligible,
 count(*) FILTER(WHERE asset_type<>'cable' AND model_revision_id IS NOT NULL) model_bound,
 count(*) FILTER(WHERE asset_type IN('server','switch','router','storage_appliance','compute_tray','switch_tray','storage','network_device','management_server')) location_eligible,
 count(*) FILTER(WHERE asset_type IN('server','switch','router','storage_appliance','compute_tray','switch_tray','storage','network_device','management_server') AND l.asset_id IS NOT NULL) location_recorded,
 count(*) FILTER(WHERE asset_type<>'cable') serial_eligible,
 count(*) FILTER(WHERE asset_type<>'cable' AND sn.n=1) serial_recorded
 FROM scoped s LEFT JOIN serials sn ON sn.ci_id=s.ci_id LEFT JOIN located l ON l.asset_id=s.ci_id)
 SELECT jsonb_build_object('project_id',$6::uuid,'deployment_id',$7::uuid,'generated_at',now(),
 'total_assets',(SELECT count(*) FROM scoped),'equipment_assets',(SELECT count(*) FROM scoped WHERE asset_type<>'cable'),
 'cable_assets',(SELECT count(*) FROM scoped WHERE asset_type='cable'),
 'physical_gpu_count',(SELECT count(DISTINCT h.ci_id) FROM cmdb.hardware_component_period h JOIN scoped s ON s.ci_id=h.root_asset_id JOIN cmdb.hardware_component hc ON hc.tenant_id=h.tenant_id AND hc.ci_id=h.ci_id WHERE h.tenant_id=$1 AND hc.component_type='gpu' AND h.fact_state IN('observed','verified') AND h.recorded_to IS NULL AND tstzrange(h.valid_from,h.valid_to,'[)') @> now()),
 'type_counts',coalesce((SELECT jsonb_agg(to_jsonb(t) ORDER BY t.count DESC,t.asset_type) FROM type_counts t),'[]'::jsonb),
 'fact_counts',coalesce((SELECT jsonb_agg(to_jsonb(t) ORDER BY t.fact_state) FROM fact_counts t),'[]'::jsonb),
 'model_counts',coalesce((SELECT jsonb_agg(to_jsonb(t) ORDER BY t.count DESC,t.model_name COLLATE "C",t.model_id) FROM models t),'[]'::jsonb),
 'model_other_count',(SELECT model_bound FROM coverage)-coalesce((SELECT sum(count) FROM models),0),
 'coverage',(SELECT to_jsonb(t) FROM coverage t))`
