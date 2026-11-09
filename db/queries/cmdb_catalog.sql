-- name: CMDBCreateModel :one
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope,tenant_id,model_type)
VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING *;

-- name: CMDBGetModel :one
SELECT * FROM cmdb.product_model WHERE model_id=$1 AND (tenant_id IS NULL OR tenant_id=sqlc.narg(tenant_id)::uuid);

-- name: CMDBGetModelRevision :one
SELECT * FROM cmdb.model_revision WHERE model_revision_id=$1 AND (tenant_id IS NULL OR tenant_id=sqlc.narg(tenant_id)::uuid);
