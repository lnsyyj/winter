# role · bootstrap

Base layer of the ADR-17 stage model. Applies the kernel and data-disk settings that `roles/prechecks` only reports; base packages and clock synchronization are handled by `roles/os-init`.

## What it does

- Base packages and clock synchronization were extracted into `roles/os-init`, a single-purpose
  role that can also run on its own. `deploy -t bootstrap` is a separate play; `-t os-init` runs first in the documented order; configure it with
  `os_init_defaults` in `roles/os-init/defaults/main.yml`.
- Optionally writes `/etc/sysctl.d/99-winter.conf` and loads `br_netfilter`.
- Optionally formats and mounts a data disk. Both steps are opt-in and off by default.

## Configuration

All values live in `group_vars/all.yml` as `bootstrap_overrides`:

```yaml
bootstrap_overrides:
  enforce_kernel: true            # write sysctl profile (kernel prechecks are mandatory per ADR-64)
  data_disk:
    device: /dev/sdb
    format_if_empty: true
    mount: true
```

## Safety

- `enforce_kernel` defaults to `true`; prechecks now require these sysctl values with no warn-only mode (ADR-64).
- `data_disk.format_if_empty` and `data_disk.mount` are false by default; formatting only runs when the device has no filesystem signature.
- Re-running is idempotent: `template` only writes on content change, `br_netfilter` is loaded only when `/sys/module/br_netfilter` is absent, and the data device is formatted and mounted only when the matching checks report it is needed.

## Failure messages

- Unsupported distribution: expected `RedHat` family, actual distribution printed with `ansible_facts.distribution`.
