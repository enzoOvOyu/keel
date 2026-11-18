-- +goose Up
ALTER TABLE fabric.configuration_target ADD COLUMN flows_batch_id uuid REFERENCES flows.script_batch;
UPDATE fabric.configuration_target t SET flows_batch_id=d.flows_batch_id
FROM fabric.engineering_dispatch d
CROSS JOIN LATERAL jsonb_to_recordset(d.payload->'targets') node(asset_id uuid)
WHERE d.flows_batch_id IS NOT NULL AND t.changeset_id=d.changeset_id AND t.asset_id=node.asset_id;

-- +goose Down
ALTER TABLE fabric.configuration_target DROP COLUMN flows_batch_id;
