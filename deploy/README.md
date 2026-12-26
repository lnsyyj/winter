# deploy · Platform Deployment Framework

Established per [ADR-17](../docs/02-研发线/04-架构师/ADR-17-部署框架.md): the structure is aligned with kolla-ansible, but the code is independent — no fork and no dependency on its Python packages.

## Single-entry interface (ADR-42/43/44, current)

All deployment work enters through one command shape. `deploy.sh` maps the action to
`winter_ops_action` and invokes `site.yml`. **All task logic lives in software roles** —
`site.yml` is thin `hosts + roles` orchestration only, and is the only playbook in `deploy/`.
Per ADR-44, orchestration logic (HA / scale / migrate / destroy) lives in each software role's
task files (e.g. `roles/postgresql/tasks/{ha,scale-out,migrate}.yml`), attached via
`include_role tasks_from:`. Operation plays are named `Operate <action> - <software>`.

```bash
./deploy.sh <action> [-i inventory/hosts.ini] [-t tag,...] [-e '{"<section>_overrides":{...}}']

# actions (only these six): deploy | prechecks | destroy | verify | reconfigure | upgrade
./deploy.sh deploy                                                      # default inventory
./deploy.sh deploy -t repo-nginx                                        # one component
./deploy.sh prechecks -t postgresql                                     # one role's prechecks
./deploy.sh deploy -t postgresql-scale-out \
    -e '{"postgresql_scale_overrides":{"nodes":["192.168.101.197","192.168.101.198"]}}'  # transactional op
./deploy.sh deploy -t postgresql-ha                                     # PG HA bootstrap
./deploy.sh deploy -t lvs-director,lvs-realserver \
    -e '{"keepalived_overrides":{"enabled":true,"vip":"192.168.101.250","interface":"ens34"},"winter_server_ha_overrides":{"database_host":"192.168.101.189","database_endpoint":"haproxy"}}'
```

**Action and `-t` are orthogonal**: the action selects WHAT to do (`deploy` = converge,
`prechecks` = read-only check, etc.); `-t` selects WHICH software/operation. `-t` is passed
straight through to `ansible-playbook --tags`. There are four tag classes:

| Tag class | Count | Meaning | Examples |
| --- | --- | --- | --- |
| Component | 22 | Select a software role (same name as the role dir) | `etcd` `postgresql` `nginx` `vmalert` |
| Operation | 7 | Transactional action, no same-name role | `postgresql-ha` `postgresql-scale-out` `postgresql-migrate` `application-ha` |
| Lifecycle | 4 | Global action | `verify` `upgrade` `reconfigure` `uninstall` |
| Precheck subtag | 7 | One category of system precheck | `system-checks.os` `system-checks.ports` `system-checks.artifacts` |

- Without `-t`, `deploy`/`prechecks` run **20 component tags**; the two LVS tags
  (`lvs-director`, `lvs-realserver`) must be opted in explicitly because they require HA
  VIP/LVS overrides. Transactional operations also require an explicit `-t` so a plain
  `deploy` can never trigger a migration or failover.
- Combine tags with commas: `-t etcd,postgresql`.
- Inventory (ADR-48): one file `inventory/hosts.ini`, **one group per process, IPs listed directly**.
  Group name = software running there, all named after the binary (ADR-49). No topology groups,
  no parent/child layering. Narrow hosts with Ansible's `--limit`. Hosts are raw IPs, so
  Patroni/etcd node names become IPs if HA is rebuilt — back up PG data before any such rebuild.
- **Per-operation variables are passed on the command line with `-e`** (see `deploy.sh --help`
  for the full list). Role defaults are the source of truth (ADR-63, in `roles/<role>/defaults/main.yml`);
  each `<section>_overrides` dict passed via `-e` is merged onto `<section>_defaults` by Ansible.
  After editing a role default, run `python3 scripts/build-role-defaults.py` to refresh the
  aggregated block in `group_vars/all.yml` — otherwise deployments read the old value.

For a per-role breakdown of what each role checks and deploys, see [roles-reference.md](./docs/roles-reference.md).

## Command reference (current CLI)

| Purpose | Command | Notes |
| --- | --- | --- |
| System prechecks | `./deploy.sh prechecks -t system-checks` | OS / resources / time / kernel / network / ports / artifacts; ADR-64 strict, fails hard |
| OS initialization | `./deploy.sh deploy -t os-init` | base tools + chrony |
| Container runtime | `./deploy.sh deploy -t podman` | standalone role (ADR-58) |
| Base dependencies | `./deploy.sh deploy -t bootstrap` | kernel sysctl + optional data disk |
| Internal repo | `./deploy.sh deploy -t repo-nginx` | must come first; all roles pull artifacts from it |
| DCS (optional) | `./deploy.sh deploy -t etcd` | also brought up by `postgresql-ha` |
| PostgreSQL / Patroni / HAProxy | `./deploy.sh deploy -t postgresql` / `-t patroni` / `-t haproxy` | single node / HA layers |
| Access layer | `./deploy.sh deploy -t nginx` | site config, self-signed cert, upstreams |
| Monitoring (5 roles) | `./deploy.sh deploy -t victoriametrics,vmalert,victorialogs,alertmanager,grafana` | each is a separate role/tag/group (ADR-59) |
| Server | `./deploy.sh deploy -t winter-server` | Go binary + systemd |
| Harbor | `./deploy.sh deploy -t harbor` | needs Docker + docker-compose + offline installer |
| HA | `./deploy.sh deploy -t application-ha -e '{"keepalived_overrides":{...},"winter_server_ha_overrides":{...}}'` | Server/Harbor replicas + Nginx upstreams + VIP |
| LVS/DR | `./deploy.sh deploy -t lvs-director,lvs-realserver -e '{"keepalived_overrides":{"lvs":{"enabled":true}}}'` | must be explicit; needs VIP/LVS overrides |
| DNS | `./deploy.sh deploy -t named` | BIND 9 authoritative DNS + multi-VIP round-robin |
| Agent | `./deploy.sh deploy -t winter-agent --limit <node>` | provisioning-phase only; no SSH at runtime |
| PG operations | `./deploy.sh deploy -t postgresql-ha` / `-t postgresql-scale-out` / `-t postgresql-scale-in` / `-t postgresql-migrate` | transactional; explicit `-t` required |
| Monitoring operations | `./deploy.sh deploy -t victoriametrics-scale-out` / `-t victoriametrics-scale-in` | transactional |
| Lifecycle | `./deploy.sh verify` / `reconfigure` / `upgrade` / `destroy` | data preserved by default on destroy |

Precheck tags: `system-checks.os` / `.resources` / `.time` / `.kernel` / `.network` / `.ports` /
`.artifacts` (global) — run one with `./deploy.sh prechecks -t system-checks.<category>`.
Every component has its own `precheck.yml` run via `./deploy.sh prechecks -t <component>`.

## System Initialization (chrony and base tools)

`os-init` installs the base OS tools and enables `chronyd`. It was extracted from `bootstrap`
so it can run alone; kernel sysctl and optional data-disk handling remain in `bootstrap`.

| Key | Meaning |
| --- | --- |
| `os_init_defaults.enabled` | Enables the role |
| `os_init_defaults.disablerepo` | Repos excluded from `dnf`, default `pgdg*` (offline sites) |
| `os_init_defaults.packages` | System dependencies and tools, default `[python3, python3-pip, curl, wget, chrony, net-tools, iproute, bind-utils, nmap-ncat, tcpdump, lsof, sysstat, psmisc, jq, tar, unzip, vim-enhanced]` (podman has its own role) |
| `os_init_defaults.chrony.enabled` | Enables and starts `chronyd` (mTLS/certificate checks depend on clock sync) |
| `os_init_defaults.chrony.servers` | Extra NTP sources; empty keeps the distribution's own pool |
| `os_init_defaults.chrony.config_file` / `include_dir` / `include_file` | Where the idempotent `include` line and drop-in are written |

With a non-empty `servers` list the role appends one `include` line to `chrony.conf` and renders
`server <name> iburst` entries into the drop-in — existing configuration is never overwritten.
Re-running is idempotent: packages are queried with `rpm -qa` before install.

## Offline Artifact Repository (ADR-14 / ADR-15)

All three on-site sources are unreliable (verified: the official PGDG site times out, EPEL has no PG17/etcd, and pip's file site times out), so all packages are **committed with the code**, published by Nginx on the management node, and pulled by nodes over the internal network.

```
deploy/artifacts/repo/
├── rpm/pgdg17/     4 RPMs for PG 17 (no contrib, see below)
├── rpm/base/       haproxy, perl-libs and other base dependencies
├── tarball/        etcd + 5 static packages for the victoriametrics stack
├── bin/            winter-server (Go single binary, cross-compiled artifact)
├── pip/            patroni and its dependency wheels
└── SHA256SUMS.txt  full transfer checksum manifest: cd deploy/artifacts/repo && sha256sum -c SHA256SUMS.txt
```

| Step | Approach |
| --- | --- |
| Build packages with internet access | `sh deploy/scripts/fetch-artifacts.sh` (reproducible; `GHPROXY=` for a direct connection, `GHPROXY=https://ghproxy.net` via mirror) |
| Transfer verification | Artifacts are transferred with git; on site, verify each item with `sha256sum -c` (ADR-14) |
| Publish | `./deploy.sh deploy -t repo-nginx`: copy to `/var/lib/winter/www/repo`; Nginx serves plain HTTP on **8082**, firewall allows only the internal subnet |
| Pull | Roles use `get_url {{ repo_nginx.base_url }}/...`; RPMs are installed locally with `dnf --disablerepo='*'`, without refreshing remote repository metadata |

### Observability Stack Artifacts (versions pinned, no latest)

| Component | Version | Artifact |
| --- | --- | --- |
| VictoriaMetrics | v1.156.0 | `victoria-metrics-linux-amd64-v1.156.0.tar.gz` |
| vmalert | v1.156.0 | `vmalert-linux-amd64-v1.156.0.tar.gz` |
| VictoriaLogs | v1.54.0 | `victoria-logs-linux-amd64-v1.54.0.tar.gz` |
| Alertmanager | 0.35.0 | `alertmanager-0.35.0.linux-amd64.tar.gz` |
| Grafana | 9.5.20 | `grafana-9.5.20.linux-amd64.tar.gz` |
| Server | `17ba4fb` | `bin/winter-server` |

Two deliberate trade-offs:

- **vmalert is not released separately upstream**; it ships only with `vmutils` (~140MB). The packaging script extracts `vmalert-prod` and repackages it into a ~14MB tarball.
- **Grafana 9.5.20 (83.6MB)** is the last stable release whose tar.gz is under GitHub's 100MB single-file limit; 11.x and later are all >170MB.

> Verified: locally via ghproxy ~18KB/s (unusable); on real machines with direct GitHub access ~1.7MB/s.
> The packaging script uses the proxy by default; with direct access use `GHPROXY= sh deploy/scripts/fetch-artifacts.sh`.

**Two pitfalls worth recording**:

1. `postgresql17-contrib` depends on a whole perl chain; HA does not use contrib, so it is excluded.
2. `dnf download --resolve` skips dependencies already installed on the build machine; the fix is a final `rpm -qa` comparison, or generating the closure in a clean container.

## Observability Stack and Server (ADR-18 / ADR-09 / ADR-33)

Each component is a separate role/tag/group (ADR-59). Ports, versions and arguments live in the
role defaults (`roles/<role>/defaults/main.yml`); roles do not hardcode ports.

| Component | Port (default) | systemd | Health endpoint |
| --- | --- | --- | --- |
| VictoriaMetrics | 8428 | `winter-victoriametrics` | `/health` |
| vmalert | 8880 | `winter-vmalert` | `/health` |
| VictoriaLogs | 9428 | `winter-victorialogs` | `/health` |
| Alertmanager | 9093 | `winter-alertmanager` | `/-/healthy` |
| Grafana | 3000 | `winter-grafana` | `/api/health` |
| Server | 8081 | `winter-server` | `/healthz` |

- All listen only on `127.0.0.1` and run as non-root users; Grafana is exposed externally only through the `https://<domain>/grafana/` reverse proxy (ADR-09), with a default datasource pointing at local VictoriaMetrics.
- Single alerting path: `vmalert → Alertmanager → webhook` (ADR-18); M0 uses placeholder rules, and the Server's HMAC webhook endpoint is not implemented yet.
- Metrics/logs are retained for 30 days; **audits live in PG, not in the logging system** (ADR-06 / ADR-32).
- `enabled: false` on a component trims the stack (ADR-18 packaging layers).
- The Server's `DATABASE_URL` / `JWT_SECRET` / admin password come from `group_vars/all.yml` `vault_*` variables (template: `all.yml.example`); roles assert explicitly and never generate weak defaults.
- Overwriting a running binary triggers `ETXTBSY`, so the Server role does `cp` into the target directory + `mv` within the same directory to atomically replace the inode, keeping the source file for idempotency.

## Agent Pre-install and Removal (ADR-35 / ADR-19 / ADR-28)

Managed nodes get the Agent during the provisioning phase; at runtime there is no SSH. Scaling the platform means installing or removing the Agent on nodes, not opening inbound ports.

```bash
# Add new hosts to [winter-agent] first, then target only them
./deploy.sh deploy -t winter-agent --limit <new-node>

# Remove the Agent (data preserved by default)
./deploy.sh destroy --limit <node>
```

| Prerequisite | Configuration |
| --- | --- |
| `winter-agent` binary in the internal repo | `repo_nginx.base_url` + `winter_agent_overrides.artifact` |
| CA certificate on the control machine | `winter_agent_overrides.cert.ca_source` |
| Nginx `grpc_pass` for the Agent service on outbound 443 | infrastructure outside this role |

Identity: `node_id` defaults to the inventory hostname and must match the certificate `CN` and `SPIFFE URI:spiffe://winter/node/<node_id>`. In `local_csr` mode the private key is generated on the node and never leaves it; a CSR is staged, and the service starts only once a certificate is issued. In `preissued` mode a key/cert pair is copied from the control machine. Safety: the service account is non-root with an explicit sudoers whitelist; data purge and user removal are opt-in.

## PostgreSQL High Availability (etcd + Patroni + HAProxy)

```bash
./deploy.sh deploy -t postgresql-ha
./deploy.sh deploy -t postgresql-ha -e '{"postgresql_cluster_overrides":{"allow_single_node_bootstrap":true}}'
```

| Component | Role | Port |
| --- | --- | --- |
| etcd ×3 | Stores cluster state, Raft leader election (must be odd) | 2379 / 2380 |
| Patroni ×3 | Manages the PG process, replication, switchover/failover, rewind | REST 8008 |
| PostgreSQL ×3 | One primary, two replicas | 5433 |
| HAProxy ×3 | Single application entry, follows Patroni `/primary` | 5434 |

> 5433/5434 instead of 5432: on the reference host 5432 is already used by another service.
> Ports live in `postgresql_defaults` / `postgresql_cluster_defaults`; roles do not hardcode them.

Verified on real machines: planned switchover succeeds; stopping Patroni + `kill -9 postgres`
triggers automatic switchover within ~10s; a restarted node rewinds and rejoins; writes through
5434 replicate. Three pitfalls: (1) never set `listen_addresses`/`port` inside the Patroni DCS
parameters; (2) `post_bootstrap` must idempotently create roles including `replicator`;
(3) under SELinux Enforcing, label 5434 as `http_port_t` and allow haproxy to connect to any port.

### Scaling the PG HA Cluster

Add new hosts to `[etcd]` / `[postgresql]` / `[patroni]` / `[haproxy]` in `inventory/hosts.ini` first.

```bash
# 3 -> 5: add two nodes at once so the etcd member count stays odd
./deploy.sh deploy -t postgresql-scale-out \
  -e '{"postgresql_scale_overrides":{"nodes":["192.168.101.197","192.168.101.198"]}}'

# 5 -> 3: remove a replica (never the leader); data is preserved
./deploy.sh deploy -t postgresql-scale-in \
  -e '{"postgresql_scale_overrides":{"removed_nodes":["192.168.101.198"]}}'

# Stop-the-world migration 5432 -> 5434
./deploy.sh deploy -t postgresql-migrate
```

Safety: etcd requires an odd final member count >= 3; scale-in verifies the target answers
`/replica` before touching it; new etcd members register with `etcdctl member add`; `serial: 1`
during scale-in prevents simultaneous DCS restarts; data is never deleted implicitly.

### Scaling the Monitoring Stack

Add new hosts to `[victoriametrics]` (and the component groups) in `inventory/hosts.ini` first.
Every name in `victoriametrics_scale_overrides.nodes` / `removed_nodes` must already be in the group.

```bash
./deploy.sh deploy -t victoriametrics-scale-out \
  -e '{"victoriametrics_scale_overrides":{"nodes":["<node>"]}}'
./deploy.sh deploy -t victoriametrics-scale-in \
  -e '{"victoriametrics_scale_overrides":{"removed_nodes":["<node>"]}}'
```

Scope: Alertmanager forms a gossip cluster (`cluster_port` default 9094), vmalert notifies every
replica, Nginx load-balances Grafana. VictoriaMetrics / VictoriaLogs stay single-node with local
storage — adding a node does **not** create a distributed datastore. At least one monitor node
must remain; data is preserved unless `purge_data: true` with an explicit `data_dirs` list.

### High Availability (Server / Harbor)

Server is stateless and Harbor is shared-storage based, so both run as multiple replicas behind
Nginx, with Keepalived providing a floating VIP on the `[keepalived]` nodes.

**VRRP alone is failover, not load balancing**: the VIP lives on one node at a time. Enable
`keepalived_overrides.lvs.enabled: true` for Keepalived's native LVS in DR mode; connections are
then scheduled across all `[nginx]` backends while real servers answer directly with the VIP as
source, bypassing the Director.

```bash
./deploy.sh deploy -t application-ha \
  -e '{"keepalived_overrides":{"enabled":true,"vip":"192.168.101.250","interface":"ens34","lvs":{"enabled":true,"scheduler":"rr"}},"winter_server_ha_overrides":{"database_host":"192.168.101.198","database_endpoint":"haproxy"}}'
```

Groups: `[keepalived]` (Director), `[nginx]` (real backends), `[winter-server]` and `[harbor]`
(replicas). With LVS enabled, `[keepalived]` and `[nginx]` must be disjoint and share L2.
Set `keepalived_overrides.vips` to one address per Director for active-active; publish all VIPs
as A records. `winter_server_ha_overrides.database_host` must point at the PG HA entry point
once Server replicas span nodes.

Harbor hard prerequisites: Docker and docker-compose on every Harbor node, an external
PostgreSQL, an external Redis, and an NFS share mounted by the role. The role fails with an
actionable message when any is missing; it never deploys an NFS or Redis server itself.

### DNS (BIND 9) and VIP Round-Robin

```bash
./deploy.sh prechecks -t named
./deploy.sh deploy -t named
```

`named` is the authoritative internal DNS for `site.domain`. It publishes one A record per
active-active VIP, resolved in this order: `named_defaults.vips` → `keepalived.vips` →
`keepalived.vip`. BIND rotates the answer order, so clients spread across Directors.

| Key | Meaning |
| --- | --- |
| `named_defaults.enabled` | Enables the role |
| `named_defaults.domain` | Zone name, defaults to `site.domain` |
| `named_defaults.vips` | Explicit A records; empty falls back to the Keepalived VIPs |
| `named_defaults.master_addresses` / `slave_addresses` | Empty derives addresses from inventory groups |
| `named_defaults.forwarders` | Upstream resolvers; empty means authoritative-only |
| `named_defaults.install_method` | `package` (dnf from host repos) or `repo` (offline RPMs) |
| `named_defaults.rpm_files` / `rpm_subdir` | BIND RPMs when `install_method=repo` |
| `named_defaults.manage_firewall` | Open `named.listen_port`/tcp and /udp with firewalld |
| `named_defaults.tsig_key_name` | TSIG key name; secret is `vault_dns_tsig_secret` |

Topology is in inventory: `[named]` (all servers), `[dns_masters]`, `[dns_slaves]` (optional).
Generate the TSIG secret with `openssl rand -base64 32` and place it only in `group_vars/all.yml`.

### Common Operations Commands

```bash
export PATH=/usr/pgsql-17/bin:$PATH
patronictl -c /etc/patroni/patroni.yml list            # view topology
patronictl -c /etc/patroni/patroni.yml switchover      # planned switchover
patronictl -c /etc/patroni/patroni.yml failover        # forced failover
etcdctl --endpoints=http://127.0.0.1:2379 endpoint health --cluster
```

## Directory Layout

```
deploy/
├── deploy.sh                  # single-entry dispatcher (ADR-42)
├── ansible.cfg
├── inventory/hosts.ini        # one file, one group per software (ADR-48/49)
├── group_vars/
│   ├── all.yml                # site config + generated role-defaults block (gitignored)
│   └── all.yml.example        # committed template with CHANGE_ME_* placeholders
├── roles/<software>/          # 26 roles: tasks/ defaults/ templates/ README.md
│   └── defaults/main.yml      # role defaults = source of truth (ADR-63)
├── scripts/
│   ├── build-role-defaults.py # aggregate role defaults into all.yml (run after edits)
│   ├── fetch-artifacts.sh     # build pinned packages with internet access
│   └── verify-ansible.sh      # static checks
├── artifacts/repo/            # offline artifact repository (committed)
├── docs/                      # manuals and references
└── site.yml                   # single entry point; thin hosts+roles orchestration (ADR-43/44)
```

> **Provisioning phase vs runtime** (ADR-35): this directory is a **provisioning-phase** tool, using ansible to install Agents, register certificates and distribute configuration.
> The platform holds **no SSH credentials at runtime**; all node operations go through the Agent.

## Quick Start

```bash
# 1. Control machine needs ansible-core, and the offline artifacts must be present
ansible-playbook --version
cd deploy && sha256sum -c artifacts/repo/SHA256SUMS.txt

# 2. Create site config from the template and fill in the vault_* values
cp group_vars/all.yml.example group_vars/all.yml && vi group_vars/all.yml

# 3. Read-only system prechecks (ADR-64: strict, fails hard)
./deploy.sh prechecks -t system-checks

# 4. Base layers in dependency order
./deploy.sh deploy -t os-init
./deploy.sh deploy -t podman
./deploy.sh deploy -t bootstrap
./deploy.sh deploy -t repo-nginx       # must precede everything that pulls artifacts

# 5. Core platform
./deploy.sh deploy -t etcd
./deploy.sh deploy -t postgresql
./deploy.sh deploy -t nginx
./deploy.sh deploy -t victoriametrics,vmalert,victorialogs,alertmanager,grafana
./deploy.sh deploy -t winter-server

# 6. Verify idempotency (second run should be changed=0)
./deploy.sh deploy -t nginx

# 7. Acceptance
./deploy.sh verify

# 8. Uninstall when needed (data volumes preserved by default)
./deploy.sh destroy
```

Static checks before a commit (no ansible-core required):

```bash
sh scripts/verify-ansible.sh
```

## Design Constraints (Read Before Making Changes)

1. **prechecks must be read-only**: every `command` needs `changed_when: false`; no package installs, no sysctl writes, no firewall changes (ADR-64: all checks fail hard).
2. **Configuration follows the ADR-63 layering**: role defaults in `roles/<role>/defaults/main.yml` (source of truth), site overrides and `vault_*` in `group_vars/all.yml`, shared globals in `site.*`. Never hardcode IPs/ports/paths in tasks.
3. **After editing a role default, rerun `python3 scripts/build-role-defaults.py`** so single-tag deploys see the new value.
4. **No hostname conditionals**: express topology with inventory groups (ADR-54/56); do not use `when: inventory_hostname == ...`.
5. **Failure messages must be actionable**: `fail_msg` must include expected value / actual value / how to fix.
6. **No secrets in the repo**: passwords and secrets go only in `group_vars/all.yml` `vault_*` (excluded by `.gitignore`).
7. **No compilation on target machines**: all Go components are cross-compiled into single binaries under `artifacts/repo/bin/` (ADR-14).

## Relationship to Documentation

- Step-by-step manual: [manual.md](./docs/manual.md) — includes HA, migration, LVS, acceptance, rollback.
- Per-role reference: [roles-reference.md](./docs/roles-reference.md) — what each role checks/deploys and how.
- etcd standalone: [etcd.md](./docs/etcd.md).
- Verification record: [test-report-2026-11-25.md](./docs/test-report-2026-11-25.md).
- Acceptance criteria: `docs/03-测试线/06-测试工程师/测试策略与验收用例.md` (TC-26: `prechecks` leaves the system unchanged, second `deploy` is `changed=0`).
- Prerequisites source: `docs/04-运维线/09-SRE-DevOps/部署与监控告警方案.md`.
