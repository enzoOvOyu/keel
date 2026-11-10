package cmdb

import (
	"encoding/json"
	contract "keel/services/api/internal/cmdbclient"
	"net/http"
)

// 列表只补当前页摘要；一次集合查询，不逐行调用详情或加载全量组件。
func (s *Service) enrichAssetList(r *http.Request, scope accessScope, items []contract.CmdbAsset) error {
	if len(items) == 0 {
		return nil
	}
	raw, e := json.Marshal(items)
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT p.asset_id,jsonb_build_object(
 'model_name',m.model_name,'variant_name',v.name,
 'primary_serial',CASE WHEN sn.n=1 THEN sn.serial ELSE NULL END,
 'identity_status',CASE WHEN sn.n=0 THEN 'unknown' WHEN sn.n>1 THEN 'conflict' WHEN sn.verified THEN 'verified' ELSE 'unverified' END,
 'registered_component_count',(SELECT count(*) FROM cmdb.hardware_component_period hp WHERE hp.tenant_id=$1 AND hp.root_asset_id=p.asset_id AND hp.recorded_to IS NULL AND tstzrange(hp.valid_from,hp.valid_to,'[)') @> now()),
 'expected_component_count',CASE WHEN p.model_revision_id IS NULL THEN NULL ELSE (SELECT coalesce(sum(ec.quantity),0) FROM cmdb.expected_component ec JOIN cmdb.model_binding_period b ON b.binding_id=ec.binding_id AND b.tenant_id=ec.tenant_id WHERE ec.tenant_id=$1 AND ec.asset_id=p.asset_id AND b.model_revision_id=p.model_revision_id AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> now()) END,
 'locations',(SELECT coalesce(jsonb_agg(jsonb_build_object('rack_id',rp.rack_id,'rack_name',c.display_name,'u_start',rp.u_start,'u_height',rp.u_height,'fact_state',rp.fact_state) ORDER BY rp.fact_state),'[]'::jsonb) FROM cmdb.rack_placement_period rp JOIN cmdb.ci c ON c.tenant_id=rp.tenant_id AND c.ci_id=rp.rack_id WHERE rp.tenant_id=$1 AND rp.asset_id=p.asset_id AND rp.recorded_to IS NULL AND tstzrange(rp.valid_from,rp.valid_to,'[)') @> now() AND `+directVisibleCI+`))
 FROM jsonb_to_recordset($6::jsonb) p(asset_id uuid,model_revision_id uuid)
 LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=p.model_revision_id LEFT JOIN cmdb.product_model m USING(model_id) LEFT JOIN cmdb.model_variant v ON v.variant_id=mr.variant_id
 CROSS JOIN LATERAL(SELECT count(DISTINCT normalized_value) n,min(normalized_value) serial,coalesce(bool_or(verification_state='verified'),false) verified FROM cmdb.external_ref er WHERE er.tenant_id=$1 AND er.ci_id=p.asset_id AND er.identifier_type='serial_number' AND er.recorded_to IS NULL AND tstzrange(er.valid_from,er.valid_to,'[)') @> now()) sn`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, raw)
	if e != nil {
		return e
	}
	defer rows.Close()
	index := map[string]int{}
	for i, a := range items {
		index[a.AssetId.String()] = i
	}
	for rows.Next() {
		var id string
		var b []byte
		if e = rows.Scan(&id, &b); e != nil {
			return e
		}
		if e = json.Unmarshal(b, &items[index[id]]); e != nil {
			return e
		}
	}
	return rows.Err()
}
