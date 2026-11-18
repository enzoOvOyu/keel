-- +goose Up
ALTER TABLE fabric.ztp_target ADD COLUMN bootstrap_parameters jsonb;
ALTER TABLE fabric.ztp_target ADD COLUMN workflow_stage text NOT NULL DEFAULT 'prepared';
ALTER TABLE fabric.ztp_target ADD COLUMN lease_seen_at timestamptz;
ALTER TABLE fabric.ztp_target ADD COLUMN management_check jsonb;
ALTER TABLE fabric.ztp_target ADD COLUMN management_check_requested_at timestamptz;
ALTER TABLE fabric.ztp_target ADD COLUMN managed_at timestamptz;
CREATE INDEX ztp_management_pending ON fabric.ztp_target(management_check_requested_at,batch_id,asset_id) WHERE management_check_requested_at IS NOT NULL;
CREATE INDEX ztp_mac_lookup ON fabric.ztp_target(management_mac,batch_id);
ALTER TABLE fabric.ztp_batch ADD COLUMN next_discovery_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX ztp_batch_discovery_due ON fabric.ztp_batch(next_discovery_at) WHERE dhcp_published;
-- +goose Down
DROP INDEX fabric.ztp_batch_discovery_due;
ALTER TABLE fabric.ztp_batch DROP COLUMN next_discovery_at;
DROP INDEX fabric.ztp_mac_lookup;
DROP INDEX fabric.ztp_management_pending;
ALTER TABLE fabric.ztp_target DROP COLUMN bootstrap_parameters,DROP COLUMN workflow_stage,DROP COLUMN lease_seen_at,DROP COLUMN management_check,DROP COLUMN management_check_requested_at,DROP COLUMN managed_at;
