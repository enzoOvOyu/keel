package kickoff

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
)

// 设备按需求组汇总，线缆与光模块只取绑定了型号修订的采购行；未选中的候选不构成 SKU。
const planningSpareSKUs = `WITH records AS (
 SELECT kind,record,record->>'model_revision_id' sku FROM kickoff.planning_record
 WHERE generation_id=$1 AND solution_key=$2 AND kind IN ('device','resource','demand','bom','spare_sku')
 AND record->>'model_revision_id' IS NOT NULL
), lines AS (
 SELECT sku, CASE WHEN kind='bom' THEN coalesce(m.model_name,record->>'label') ELSE coalesce(nullif(record->>'model_label',''),record->>'label') END label,
 coalesce(record->>'asset_type',m.model_type,CASE record->>'procurement_kind' WHEN 'optic_requirement' THEN 'optic' ELSE 'cable' END) asset_type,
 coalesce((record->>'quantity')::integer,0) quantity, record->>'status' status, record->>'length_m' length_m,
 (record->>'requested_material_quantity')::integer requested
 FROM records LEFT JOIN cmdb.model_revision mr ON kind='bom' AND mr.model_revision_id=sku::uuid LEFT JOIN cmdb.product_model m USING(model_id)
 WHERE (kind IN ('demand','spare_sku') OR (kind='bom' AND record->>'procurement_kind' IN ('cable','optic_requirement')))
 UNION ALL
 SELECT r.sku,m.model_name,CASE WHEN r.kind='resource' THEN 'rack' ELSE r.record->>'asset_type' END,
 1,r.record->>'status',NULL,NULL FROM records r
 JOIN cmdb.model_revision mr ON mr.model_revision_id=r.sku::uuid JOIN cmdb.product_model m USING(model_id)
 WHERE r.kind='resource' OR (r.kind='device' AND r.record ? 'assembly_template_path'
 AND r.record->>'assembly_template_path'<>'rack-scale-system')
), skus AS (
 SELECT sku,min(label) label,min(asset_type) asset_type,max(length_m) length_m,
 coalesce(sum(quantity) FILTER (WHERE status NOT IN ('planned_spare','additional_spare')),0) used,
 coalesce(sum(quantity) FILTER (WHERE status='planned_spare'),0) planned,
 coalesce(sum(quantity) FILTER (WHERE status='additional_spare'),0) extra,max(requested) requested
 FROM lines GROUP BY sku
)`

// 在首次确认事务中写入额外备件。整机逐台建档，散件按型号和数量建档；随后沿既有分批入库任务处理。
func stageAdditionalSpares(ctx context.Context, tx pgx.Tx, generation uuid.UUID, solution string, quantities map[string]int) (int64, error) {
	if len(quantities) == 0 {
		return 0, nil
	}
	for sku, n := range quantities {
		if _, err := uuid.Parse(sku); err != nil || n < 0 || n > 100000 {
			return 0, iam.Invalid
		}
	}
	var matches int
	var records int64
	err := tx.QueryRow(ctx, planningSpareSKUs+`, matched AS (
 SELECT s.*,v.value::integer n FROM jsonb_each_text($3::jsonb) v JOIN skus s ON s.sku=v.key
 ), requested AS (
 SELECT * FROM matched WHERE asset_type NOT IN ('cable','optic')
 ), units AS (
 SELECT r.*,i, CASE WHEN asset_type IN ('optic','cable','adapter') THEN n ELSE 1 END qty
 FROM requested r CROSS JOIN LATERAL generate_series(1,CASE WHEN asset_type IN ('optic','cable','adapter') AND n>0 THEN 1 ELSE n END) i
 ), entries AS (
 SELECT *, 'extra-spare:'||sku||':'||i id, label||' · 备件 '||left(sku,8)||'-'||i name FROM units
 ), inserted AS (
 INSERT INTO kickoff.planning_record(generation_id,solution_key,record_key,kind,record)
 SELECT $1,$2,id,'spare_sku',jsonb_build_object('record_key',id,'kind','spare_sku','status','additional_spare',
 'model_revision_id',sku,'label',label,'asset_type',asset_type,'quantity',qty,
 'item',jsonb_build_object('item_key',id,'entity_type','device','model_revision_id',sku,
 'attributes',jsonb_build_object('display_name',name,'asset_type',asset_type,'engineering',jsonb_build_object(
 'planning.inventory_role','spare','planning.stock_quantity',qty::text))))
 FROM entries RETURNING 1
 ) SELECT (SELECT count(*) FROM matched),(SELECT count(*) FROM inserted)`, generation, solution, marsh(quantities)).Scan(&matches, &records)
	if err == nil && matches != len(quantities) {
		return 0, iam.Invalid
	}
	return records, err
}

func materialSpares(demands []c.KickoffPlanningMaterialDemand, models map[uuid.UUID]cm.CmdbModelRevision, records []c.KickoffPlanningRecord) ([]c.KickoffPlanningRecord, []c.KickoffPlanningIssue) {
	if len(demands) == 0 {
		return nil, nil
	}
	used := make(map[uuid.UUID]int, len(demands))
	for _, row := range records {
		switch deref(row.ProcurementKind) {
		case "cable", "optic_requirement":
			if row.Kind == "bom" && row.ModelRevisionId != nil {
				used[*row.ModelRevisionId] += deref(row.Quantity)
			}
		}
	}
	var spares []c.KickoffPlanningRecord
	var issues []c.KickoffPlanningIssue
	for _, demand := range demands {
		id, assetType := demand.ModelRevisionId, string(demand.MaterialType)
		model := models[id]
		ext := deref(model.Specification.Extensions)
		label := deref(demand.Label)
		for _, key := range []string{"manufacturer_part_number", "legacy_opn"} {
			if name, ok := ext[key].(string); ok && name != "" {
				label = name
				break
			}
		}
		if label == "" {
			label = model.RevisionLabel
		}
		extra := demand.Quantity - used[id]
		if extra < 0 {
			issues = append(issues, c.KickoffPlanningIssue{
				Code: "MATERIAL_DEMAND_SHORTAGE", Severity: "warning", Scope: "cable", Subject: label, Count: -extra,
				Message: fmt.Sprintf("需求录入 %d，方案使用 %d，差 %d / Entered %d, used %d, short %d", demand.Quantity, used[id], -extra, demand.Quantity, used[id], -extra),
			})
		}
		quantity := max(0, extra)
		key := "material-spare:" + id.String()
		row := c.KickoffPlanningRecord{
			RecordKey: key, Kind: "spare_sku", Status: "planned_spare", Label: label, AssetType: &assetType,
			ModelRevisionId: &id, Quantity: &quantity, RequestedMaterialQuantity: &demand.Quantity,
		}
		if quantity > 0 {
			name := label + " · 备件"
			engineering := map[string]string{"planning.inventory_role": "spare", "planning.stock_quantity": fmt.Sprint(quantity)}
			row.Item = &c.KickoffInteractiveItem{ItemKey: key, EntityType: "device", ModelRevisionId: &id}
			row.Item.Attributes.DisplayName = &name
			row.Item.Attributes.AssetType = &assetType
			row.Item.Attributes.Engineering = &engineering
		}
		if length, ok := ext["length_m"].(float64); ok && length > 0 {
			meters := float32(length)
			row.LengthM = &meters
		}
		spares = append(spares, row)
	}
	return spares, issues
}
