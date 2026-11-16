-- name: CMDBCreateCI :one
INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name,lifecycle_state)
VALUES($1,$2,$3,$4,$5) RETURNING *;

-- name: CMDBGetCI :one
SELECT * FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2;

-- name: CMDBLockCI :one
SELECT * FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE;

-- name: CMDBCreateAsset :exec
INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,device_subtype,fact_state,planned_asset_key,provenance,attributes)
VALUES($1,$2,$3,$4,$5,$6,$7,$8);

-- name: CMDBGetAsset :one
SELECT * FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2;

-- name: CMDBRecordAssetVersion :exec
INSERT INTO cmdb.asset_version(tenant_id,ci_id,revision,ci_type,display_name,lifecycle_state,asset_type,device_subtype,fact_state,planned_asset_key,provenance,attributes,created_at,updated_at,model_revision_id,parent_asset_id,assembly_template_path)
SELECT c.tenant_id,c.ci_id,c.revision,c.ci_type,c.display_name,c.lifecycle_state,a.asset_type,a.device_subtype,a.fact_state,a.planned_asset_key,a.provenance,a.attributes,c.created_at,c.updated_at,
(SELECT model_revision_id FROM cmdb.model_binding_period WHERE tenant_id=c.tenant_id AND asset_id=c.ci_id AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> c.updated_at),a.parent_asset_id,a.assembly_template_path
FROM cmdb.ci c JOIN cmdb.asset a USING(ci_id,tenant_id) WHERE c.tenant_id=$1 AND c.ci_id=$2;

-- name: CMDBAddExternalRef :one
INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$13,$13,$14,$15,$16,$17) RETURNING *;

-- name: CMDBFindIdentity :many
SELECT DISTINCT c.* FROM cmdb.external_ref e JOIN cmdb.ci c USING(tenant_id,ci_id)
WHERE e.tenant_id=$1 AND e.identifier_type=$2 AND e.normalized_value=$3
AND (sqlc.arg(provider)::text='' OR e.provider=sqlc.arg(provider))
AND e.provider_instance IS NOT DISTINCT FROM sqlc.narg(provider_instance)::text
AND e.entity_family=sqlc.arg(entity_family)
AND e.scope_ci_id IS NOT DISTINCT FROM sqlc.narg(scope_ci_id)::uuid
AND e.generation IS NOT DISTINCT FROM sqlc.narg(generation)::text
AND e.parent_external_ref_id IS NOT DISTINCT FROM sqlc.narg(parent_external_ref_id)::uuid
AND tstzrange(e.valid_from,e.valid_to,'[)') @> sqlc.arg(valid_at)::timestamptz
AND tstzrange(e.recorded_from,e.recorded_to,'[)') @> sqlc.arg(known_at)::timestamptz
AND e.verification_state NOT IN ('rejected','candidate')
ORDER BY c.ci_id LIMIT 201;
