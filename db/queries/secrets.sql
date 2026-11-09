-- name: InsertSecret :exec
INSERT INTO platform.secret_record (secret_ref,purpose,scope,owner,ciphertext,nonce,key_version)
VALUES ($1,$2,$3,$4,$5,$6,$7);
-- name: GetSecret :one
SELECT * FROM platform.secret_record WHERE secret_ref=$1 AND purpose=$2 AND scope=$3 AND owner=$4;
-- name: RotateSecret :execrows
UPDATE platform.secret_record SET ciphertext=$2,nonce=$3,key_version=$4,rotated_at=now()
WHERE secret_ref=$1 AND key_version=$5 AND ciphertext=$6;
-- name: FindSecret :one
SELECT secret_ref FROM platform.secret_record WHERE purpose=$1 AND scope=$2 AND owner=$3;
