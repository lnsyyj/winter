-- Agent pull-mode authentication (review finding 2.1).
-- ADR-28 specifies mTLS with a two-tier CA; that full PKI is a separate
-- delivery. This table provides the minimal credential for the pull endpoint:
-- a random 256-bit token, hash stored only (same pattern as refresh_tokens).
-- When mTLS ships, add agent_certs.status check alongside this credential.
--
-- Idempotent: runMigrations re-executes all files on every startup.

create table if not exists agent_tokens (
    id          uuid primary key default gen_random_uuid(),
    agent_id    text not null unique,
    token_hash  text not null unique,
    cluster_id  uuid references clusters(id) on delete set null,
    revoked_at  timestamptz,
    expires_at  timestamptz not null,
    created_at  timestamptz not null default now()
);

create index if not exists agent_tokens_cluster_idx on agent_tokens (cluster_id);
