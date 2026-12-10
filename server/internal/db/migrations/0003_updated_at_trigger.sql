-- Keep updated_at truthful without touching any handler (2026-12-10).
-- 0002 added the columns but nothing maintained them, so they always held the
-- migration timestamp. A BEFORE UPDATE trigger is path-independent: API, agent
-- and manual SQL all update the column automatically.
--
-- Idempotent: runMigrations re-executes this file on every startup.
-- Uses CREATE OR REPLACE FUNCTION and a DO block for trigger existence.

create or replace function set_updated_at()
returns trigger
language plpgsql
as $$
begin
  new.updated_at = now();
  return new;
end;
$$;

do $$
declare
  t text;
begin
  foreach t in array array['users','regions','azs','clusters','hosts','tasks']
  loop
    if not exists (
      select 1 from pg_trigger
      where tgname = 'trg_' || t || '_updated_at'
        and tgrelid = t::regclass
    ) then
      execute format(
        'create trigger trg_%I_updated_at before update on %I '
        'for each row execute function set_updated_at()', t, t);
    end if;
  end loop;
end $$;
