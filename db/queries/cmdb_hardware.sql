-- name: CMDBHardwarePeriodAsOf :one
SELECT h.component_type,p.* FROM cmdb.hardware_component h
JOIN cmdb.hardware_component_period p USING(tenant_id,ci_id)
WHERE h.tenant_id=$1 AND h.ci_id=$2
AND tstzrange(p.valid_from,p.valid_to,'[)') @> sqlc.arg(valid_at)::timestamptz
AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> sqlc.arg(known_at)::timestamptz;
