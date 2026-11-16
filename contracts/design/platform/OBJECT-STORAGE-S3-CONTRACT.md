# Object Storage Contract — S3 Compatible

## 1. Decision

All uploaded files and generated artifacts use the S3 protocol through a storage abstraction. Development uses the user's MinIO deployment. Production may use AWS S3 or another S3-compatible service without changing business modules.

## 2. Required operations
- Put object.
- Get object/stream.
- Head object.
- Delete object (permission and lifecycle controlled).
- Multipart upload for large files where supported.
- Presigned download URL with short expiry where appropriate.
- Object metadata and content hash.

## 3. Configuration
- endpoint URL
- region
- bucket
- access key reference
- secret key reference
- path-style addressing toggle (MinIO commonly requires it depending on deployment)
- TLS verification policy
- server-side encryption option
- upload size limit
- presigned URL TTL

Secrets are stored through the platform `SecretStore` contract in `TECHNICAL-FOUNDATION.md`. V1 uses AES-256-GCM encrypted PostgreSQL records with `KEEL_SECRET_MASTER_KEY` injected by deployment. Initial bootstrap credentials may be supplied by environment and migrated into SecretStore. Admin APIs only write secrets and return `secret_ref`/configured state; they never return secret values.

## 4. Object key convention
`tenant/{tenant_id}/project/{project_id}/{domain}/{yyyy}/{mm}/{object_id}/{safe_filename}`

Do not use user-provided filename as the whole key. Sanitize display filename and keep original metadata separately.

## 5. Domain ownership
- Kickoff owns source file metadata/import references.
- CMDB owns model document/source references where needed.
- Provision later owns installation artifact references.
- Object bytes live in S3-compatible storage, not PostgreSQL.
- PostgreSQL stores object key, bucket reference, content type, size, checksum, tenant/project scope, uploader and lifecycle metadata.

## 6. Reliability and security
- Verify checksum after upload.
- Enforce tenant/project authorization before presigned URL generation.
- Do not make buckets public.
- Use least-privilege bucket credentials.
- Large file parsing streams from object storage; avoid loading full files into memory.
- Retention/deletion follows owning domain policy and audit.
- MinIO local development integration test is required.
