# system-checks · Pre-deployment checks (read-only)

Corresponds to installation/deployment manual phase C3 and test case TC-26. **This role must not modify the system**: no package installation, no sysctl writes, no firewall changes.

> **Scope (ADR-35)**: This role serves only the **provisioning phase** — run by implementation personnel with ansible to confirm the environment before installation.
> **Runtime** prechecks (managed clusters, routine operations) are executed locally by the Agent (implemented in Go), not via ansible or SSH.
> The **checklist must be identical** on both sides, with contract tests preventing drift: the same test cases are fed to both this role and the Agent's precheck implementation.

## Checks

| File | What it checks | On failure |
| --- | --- | --- |
| `tasks/precheck.yml` | Action dispatcher; no group validity check (ADR-56: hosts: already guarantees membership) | — |
| `tasks/os.yml` | OS baseline against `prechecks_supported_os` whitelist (ADR-57) | Fail with actual OS + whitelist config hint |
| `tasks/resources.yml` | Management plane min vCPU / RAM / free root GB (all configurable); managed node ≥N data disks | Fail unconditionally (ADR-64); thresholds configurable in `prechecks.*` |
| `tasks/time.yml` | chronyd running, offset ≤1s | Fail; clock drift causes cephadm to fail immediately |
| `tasks/kernel.yml` | overcommit_memory / max_map_count | Fail unconditionally (ADR-64) |
| `tasks/network.yml` | Default route, DNS resolution, SELinux status | Fail if no route (outbound connectivity impossible) |
| `tasks/ports.yml` | Required ports free on management node | Fail unconditionally (ADR-64: no warn-only mode) |
| `tasks/artifacts.yml` | Internal repo / Harbor reachable (mandatory) | Fail and advise deploying `repo-nginx` first |

## What to check on failure

1. Read `fail_msg` first — it should contain "expected value / actual value / how to fix". If it only says "check failed", that task needs rewriting.
2. Rerun a single category to avoid being buried by other failures:
   ```bash
   ./deploy.sh prechecks -t system-checks.time
   ```
3. With multiple nodes, use `--limit` to narrow the scope:
   ```bash
   ./deploy.sh prechecks -t system-checks --limit node02
   ```
4. If still unclear, verify the inventory groups are correct — many "variable undefined" errors actually mean a host landed in the wrong group.

## Variables

All are under `prechecks:` in `deploy/group_vars/all.yml`, not hardcoded in this role. ADR-45 removed role defaults; all.yml is the single config source.

Resource thresholds are fully tunable:

| Variable | Default | Meaning |
| --- | --- | --- |
| `management_min_vcpus` | 15 | Minimum CPU cores on a management node |
| `management_min_memory_mb` | 24576 | Minimum RAM in MB (24G) |
| `management_min_root_free_gb` | 350 | Minimum free root space in GB |
| `ceph_node_min_data_disks` | 3 | Minimum OSD data disks per Ceph node |

For a small lab or test machine, lower the `management_min_*` values. ADR-64 removed all warn-only switches: every check fails hard.

The strictness switch can also be overridden on the command line without editing group_vars:

```bash
./deploy.sh prechecks -t system-checks.resources -e '{"prechecks":{"management_min_vcpus":2,"management_min_memory_mb":4096}}'
```

Thresholds live in `prechecks.*` and can be overridden at runtime with `-e`.

## Known trade-offs

- **Resource check is always strict** (ADR-64): adjust `management_min_*` thresholds for a small lab VM.
- **Data disk check is always strict** (ADR-64): adjust `ceph_node_min_data_disks` for single-disk lab hosts.
- **Kernel parameters are mandatory** (ADR-64): `bootstrap` writes them; the precheck fails if they are missing.
- **Artifact reachability is mandatory** (ADR-64): `prechecks.artifact_targets` must be configured; unreachable targets abort the run. Deploy `repo-nginx` first.
