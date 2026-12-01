package kickoff

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"keel/services/api/internal/iam"
)

// 设备按需求组汇总，线缆与光模块只取绑定了型号修订的采购行；未选中的候选不构成 SKU。
const planningSpareSKUs = `WITH records AS (
 SELECT kind,record,record->>'model_revision_id' sku FROM kickoff.planning_record
 WHERE generation_id=$1 AND solution_key=$2 AND kind IN ('device','resource','demand','bom','spare_sku')
 AND record->>'model_revision_id' IS NOT NULL
), lines AS (
 SELECT sku, CASE WHEN kind='bom' THEN coalesce(m.model_name,record->>'label') ELSE coalesce(nullif(record->>'model_label',''),record->>'label') END label,
 coalesce(record->>'asset_type',m.model_type,CASE record->>'procurement_kind' WHEN 'optic_requirement' THEN 'optic' ELSE 'cable' END) asset_type,
 coalesce((record->>'quantity')::integer,0) quantity, record->>'status' status, record->>'length_m' length_m
 FROM records LEFT JOIN cmdb.model_revision mr ON kind='bom' AND mr.model_revision_id=sku::uuid LEFT JOIN cmdb.product_model m USING(model_id)
 WHERE (kind IN ('demand','spare_sku') OR (kind='bom' AND record->>'procurement_kind' IN ('cable','optic_requirement')))
 UNION ALL
 SELECT r.sku,m.model_name,CASE WHEN r.kind='resource' THEN 'rack' ELSE r.record->>'asset_type' END,
 1,r.record->>'status',NULL FROM records r
 JOIN cmdb.model_revision mr ON mr.model_revision_id=r.sku::uuid JOIN cmdb.product_model m USING(model_id)
 WHERE r.kind='resource' OR (r.kind='device' AND r.record ? 'assembly_template_path'
 AND r.record->>'assembly_template_path'<>'rack-scale-system')
), skus AS (
 SELECT sku,min(label) label,min(asset_type) asset_type,max(length_m) length_m,
 coalesce(sum(quantity) FILTER (WHERE status NOT IN ('planned_spare','additional_spare')),0) used,
 coalesce(sum(quantity) FILTER (WHERE status='planned_spare'),0) planned,
 coalesce(sum(quantity) FILTER (WHERE status='additional_spare'),0) extra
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
	err := tx.QueryRow(ctx, planningSpareSKUs+`, requested AS (
 SELECT s.*,v.value::integer n FROM jsonb_each_text($3::jsonb) v JOIN skus s ON s.sku=v.key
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
 ) SELECT (SELECT count(*) FROM requested),(SELECT count(*) FROM inserted)`, generation, solution, marsh(quantities)).Scan(&matches, &records)
	if err == nil && matches != len(quantities) {
		return 0, iam.Invalid
	}
	return records, err
}
