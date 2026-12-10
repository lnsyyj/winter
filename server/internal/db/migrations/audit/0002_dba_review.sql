-- DBA review fixes — AUDIT database (2026-12-10).
-- Separate from the business migration: this file runs against the audit pool.
-- Every statement is idempotent (migrations re-run on every startup).

-- 1. One intent per trace. The two-phase protocol creates exactly one intent
--    per write; a unique constraint prevents duplicate/forged intents.
do $$
begin
  if not exists (
    select 1 from pg_constraint
    where conname = 'audit_intents_trace_uniq' and conrelid = 'audit_intents'::regclass
  ) then
    alter table audit_intents add constraint audit_intents_trace_uniq unique (trace_id);
  end if;
end $$;

-- 2. Audit results: closed set written by auditMutatingActions in api.go —
--    "ok" on success, "error" when HTTP status >= 400. Verified against code.
do $$
begin
  if not exists (
    select 1 from pg_constraint
    where conname = 'audit_results_status_check' and conrelid = 'audit_results'::regclass
  ) then
    alter table audit_results add constraint audit_results_status_check
      check (status in ('ok', 'error')) not valid;
  end if;
end $$;

-- 3. Time-range queries on intents (compliance exports) need an index.
create index if not exists audit_intents_created_idx on audit_intents (created_at desc);
