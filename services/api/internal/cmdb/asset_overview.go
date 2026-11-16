package cmdb

import (
	"encoding/json"
	"keel/services/api/internal/platform/database"
	"net/http"

	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// 单条查询固定当前读快照；预期数量来自模板，实际数量只统计已登记物理 CI。
func (s *Service) assetOverview(w http.ResponseWriter, r *http.Request) error {
	out, err := s.assetOverviewValue(r, s.IAM.Pool)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) assetOverviewValue(r *http.Request, db database.DBTX) (out contract.CmdbAssetOverviewResponse, err error) {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return out, e
	}
	scope, e := s.authorize(r, db, id, "cmdb.assets.read")
	if e != nil {
		return out, e
	}
	var raw []byte
	e = db.QueryRow(r.Context(), `SELECT jsonb_build_object('asset',`+assetJSON+`,
 'generated_at',now(),
 'component_count',(SELECT count(DISTINCT h.ci_id) FROM cmdb.hardware_component_period h WHERE h.tenant_id=$1 AND h.root_asset_id=$6 AND h.fact_state IN('observed','verified') AND h.recorded_to IS NULL AND tstzrange(h.valid_from,h.valid_to,'[)') @> now()),
 'expected_component_count',(SELECT coalesce(sum(ec.quantity),0) FROM cmdb.expected_component ec JOIN cmdb.model_binding_period b ON b.binding_id=ec.binding_id AND b.tenant_id=ec.tenant_id WHERE ec.tenant_id=$1 AND ec.asset_id=$6 AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> now()),
 'interface_count',(SELECT count(DISTINCT p.ci_id) FROM cmdb.network_interface_period p WHERE p.tenant_id=$1 AND p.owner_asset_id=$6 AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()),
 'connection_count',(SELECT count(DISTINCT p.connection_id) FROM cmdb.connection_period p JOIN cmdb.physical_connection pc ON pc.ci_id=p.connection_id AND pc.tenant_id=p.tenant_id WHERE p.tenant_id=$1 AND $6 IN(p.owner_asset_a_id,p.owner_asset_b_id) AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=pc.endpoint_a_id AND `+visibleEndpointCI+`)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=pc.endpoint_b_id AND `+visibleEndpointCI+`)
 AND (pc.cable_id IS NULL OR EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=pc.cable_id AND `+directVisibleCI+`))))
 FROM cmdb.ci c JOIN cmdb.asset a USING(tenant_id,ci_id)
 LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=c.tenant_id AND mb.asset_id=c.ci_id AND mb.recorded_to IS NULL AND tstzrange(mb.valid_from,mb.valid_to,'[)') @> now()
 LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id LEFT JOIN cmdb.product_model pm ON pm.model_id=mr.model_id
 WHERE c.tenant_id=$1 AND c.ci_id=$6 AND `+directVisibleCI, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id).Scan(&raw)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	values := []contract.CmdbAsset{out.Asset}
	s.enrichDeliveryProgress(r, values)
	out.Asset = values[0]
	return out, nil
}
