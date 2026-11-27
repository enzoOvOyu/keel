-- +goose NO TRANSACTION
-- +goose Up
-- 批量写入的端接校验按已知端口 CI 查时态期间。先按身份查少量版本，
-- 保留原 GiST 约束继续核验时间范围和端口占用。
CREATE INDEX CONCURRENTLY network_port_period_ci_lookup
    ON cmdb.network_port_period (tenant_id, ci_id);

-- 已规划连接的关联、关停和规格补齐始终定位同一个连接 CI。
CREATE INDEX CONCURRENTLY connection_period_ci_lookup
    ON cmdb.connection_period (tenant_id, connection_id);

-- +goose Down
DROP INDEX CONCURRENTLY cmdb.connection_period_ci_lookup;
DROP INDEX CONCURRENTLY cmdb.network_port_period_ci_lookup;
