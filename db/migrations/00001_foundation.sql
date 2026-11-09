-- +goose Up
CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE SCHEMA platform;
CREATE SCHEMA kickoff;
CREATE TABLE platform.secret_record (
 secret_ref uuid PRIMARY KEY,
 purpose text NOT NULL,
 scope text NOT NULL,
 owner text NOT NULL,
 ciphertext bytea NOT NULL,
 nonce bytea NOT NULL CHECK (octet_length(nonce) = 12),
 key_version text NOT NULL,
 metadata jsonb NOT NULL DEFAULT '{}',
 created_at timestamptz NOT NULL DEFAULT now(),
 rotated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE kickoff.job (
 job_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL,
 project_id uuid NOT NULL,
 kind text NOT NULL CHECK (kind IN ('import','projection')),
 idempotency_key text NOT NULL,
 payload jsonb NOT NULL,
 checkpoint jsonb NOT NULL DEFAULT '{}',
 status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','succeeded','failed','cancelled')),
 attempts integer NOT NULL DEFAULT 0,
 max_attempts integer NOT NULL DEFAULT 3 CHECK (max_attempts BETWEEN 1 AND 10),
 available_at timestamptz NOT NULL DEFAULT now(),
 lease_until timestamptz,
 lease_token uuid,
 cancel_requested boolean NOT NULL DEFAULT false,
 error_code text,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (tenant_id, project_id, kind, idempotency_key)
);
CREATE INDEX job_claim ON kickoff.job (available_at, created_at) WHERE status IN ('queued','running');
-- +goose Down
DROP SCHEMA kickoff CASCADE;
DROP SCHEMA platform CASCADE;
