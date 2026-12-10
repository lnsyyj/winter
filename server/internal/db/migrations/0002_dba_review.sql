-- DBA review fixes — business database (2026-12-10).
-- Forward-compatible: runMigrations re-executes ALL files on every startup,
-- so every statement here must be idempotent.
-- DO NOT edit 0001_business.sql; deployed databases already have it.
--
-- Scope: constraints, indexes, missing columns. No column type changes and no
-- data rewrites, so existing rows and all current handlers keep working.

-- 1. clusters: unique name within an AZ. az_id is nullable, so use
--    NULLS NOT DISTINCT (PG15+) to prevent two unassigned clusters sharing a name.
--    NOTE: UNIQUE does NOT support NOT VALID (PG docs: only FK and CHECK do).
--    If legacy duplicates exist this fails startup — fail-closed by design.
--    Pre-deploy check:
--      select az_id, name, count(*) from clusters group by az_id, name having count(*) > 1;
do $$
begin
  if not exists (
    select 1 from pg_constraint
    where conname = 'clusters_az_name_uniq' and conrelid = 'clusters'::regclass
  ) then
    alter table clusters add constraint clusters_az_name_uniq
      unique nulls not distinct (az_id, name);
  end if;
end $$;

-- 2. ADR-32 §5: last_drift_at was specified but never migrated.
--    updated_at enables change tracing (0001 only had created_at).
alter table clusters add column if not exists last_drift_at timestamptz;
alter table clusters add column if not exists updated_at timestamptz not null default now();
alter table hosts    add column if not exists updated_at timestamptz not null default now();
alter table users    add column if not exists updated_at timestamptz not null default now();
alter table tasks    add column if not exists updated_at timestamptz not null default now();
alter table regions  add column if not exists updated_at timestamptz not null default now();
alter table azs      add column if not exists updated_at timestamptz not null default now();

-- 3. Indexes for foreign keys PostgreSQL does NOT create automatically.
--    Without these, deleting/updating a parent row scans the child table.
create index if not exists clusters_az_idx      on clusters (az_id);
create index if not exists hosts_cluster_idx    on hosts (cluster_id);
create index if not exists tasks_created_by_idx on tasks (created_by);

-- 4. Tasks: guard against negative attempt counts (corrupt worker state).
do $$
begin
  if not exists (
    select 1 from pg_constraint
    where conname = 'tasks_attempt_nonneg' and conrelid = 'tasks'::regclass
  ) then
    alter table tasks add constraint tasks_attempt_nonneg check (attempt_count >= 0);
  end if;
end $$;

-- 5. Tasks: database-level whitelist mirrors task.AllowedTypes. Defense in depth:
--    callers bypassing the API cannot inject arbitrary task types.
--    NOTE: adding a new template requires a new migration to extend this list.
do $$
begin
  if not exists (
    select 1 from pg_constraint
    where conname = 'tasks_type_allowed' and conrelid = 'tasks'::regclass
  ) then
    alter table tasks add constraint tasks_type_allowed check (type in (
      'cluster.create','cluster.import','cluster.sync','cluster.delete',
      'host.precheck','pool.create','osd.create'
    ) not valid);
  end if;
end $$;

-- 6. User name length bound (API already enforces, DB now enforces too).
do $$
begin
  if not exists (
    select 1 from pg_constraint
    where conname = 'users_username_len' and conrelid = 'users'::regclass
  ) then
    alter table users add constraint users_username_len check (length(username) between 1 and 128) not valid;
  end if;
end $$;
