# role: os-init

Single-purpose system initialization (ADR-17): installs the base OS tools and enables clock
synchronization with chrony. It was extracted from `roles/bootstrap` so it can be deployed on its
own; `bootstrap` is a separate play that applies kernel/data-disk settings.

## What it does

- Installs missing system dependencies and operational tools from the OS installation media
  (BaseOS/AppStream): core tools (`python3`, `python3-pip`, `curl`, `wget`, `chrony`),
  network utilities (`net-tools`, `iproute`, `bind-utils`, `nmap-ncat`, `tcpdump`),
  diagnostics (`lsof`, `sysstat`, `psmisc`, `jq`), and archive/editor tools
  (`tar`, `unzip`, `vim-enhanced`). It queries `rpm -qa` first: on sites with unreachable
  third-party repositories a blind `dnf` call hangs even when every package is already present.
- Enables and starts `chronyd` (mTLS and certificate checks depend on clock sync).
- Uses `disablerepo: "pgdg*"` on the `dnf` call so offline sites do not fail
  refreshing unreachable third-party repository metadata (same convention as all other roles).
- Optionally adds extra NTP sources via an include file. Existing `chrony.conf` content is never
  overwritten: one `include` line is appended idempotently and a drop-in is rendered under
  `/etc/chrony.d/`.
- Reports `chronyc tracking` after convergence; initial synchronization may take a few seconds.

## Configuration

All values live in `roles/os-init/defaults/main.yml` as `os_init_defaults`:

```yaml
os_init_defaults:
  disablerepo: "pgdg*"
  packages: [python3, python3-pip, curl, wget, chrony, net-tools, iproute, bind-utils, nmap-ncat, tcpdump, lsof, sysstat, psmisc, jq, tar, unzip, vim-enhanced]
  chrony:
    enabled: true
    servers: [time.corp.local, 10.0.0.1]
```

`servers: []` (the default) keeps the distribution's own pool configuration. Non-empty `servers`
adds `server <name> iburst` lines to the include file.

## Prechecks

Read-only and idempotent:

```bash
./deploy.sh prechecks -t os-init
```

Checks: supported distribution, package and chrony configuration validity, NTP server token
format, chrony config parent directory and the chronyd unit status (reported, not required before
installation). Every command task uses `changed_when: false`.

## Standalone use

```bash
./deploy.sh deploy -t os-init
./deploy.sh deploy -t bootstrap
```

Target hosts come from `[os-init]`, declared as `[os-init]` in `inventory/hosts.ini`. Bootstrap-only concerns (kernel sysctl and data disk) remain in `roles/bootstrap`.
