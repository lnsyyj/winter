# Role 部署参考手册：部署什么 / 怎么部署 / 每个 task 的手动命令

> **用途**：逐 task 查看每个 role 部署了什么、Ansible 怎么做的、手动等价命令是什么。
> **姊妹篇**：检查视角见 [roles-reference.md](./roles-reference.md)（每个 role 检查什么 / 怎么检查）。
> **真相源**：`deploy/roles/<role>/tasks/deploy.yml`；本文是逐 task 视图，代码变更时须同步更新。
> **命令说明**：手动命令中的 `{{ ... }}` 是 Jinja 变量，取值来自 `group_vars/all.yml` 的对应软件字典；
> `shell`/`command` 类直接摘录源码原文（最准确），`template` 类需在控制机渲染后再传。
> **⚠️ fail-safe（ADR-65）**：role 分发器未收到显式 action 时默认跑**只读** precheck/validate/acceptance，
> 不会默认部署。所有正常部署都通过 `deploy.sh`（它显式传 `winter_ops_action`）。

## 0. 怎么读这份文档

每个 role 分三块：**部署什么**（结果清单）、**怎么部署**（套路摘要）、**逐 task 手动命令**（表格）。
表格列：序号 / task 名 / Ansible 模块 / 手动等价命令。

**通用部署套路**（不是每个 role 全有）：断言前置 → 收集现状只装缺失 → 从内部 repo 拉制品并校验 → 建账号/目录/权限 → 渲染配置与 unit → `flush_handlers` → 启服务 → 防火墙/SELinux → 健康等待 → 报告。

### 0.0 变更操作确认开关（ADR-66）

执行**非 prechecks** 操作前，可让每个 role 暂停确认：把 `winter_ops_confirm_each_role: true`
写入 `group_vars/all.yml`（模板见 `all.yml.example`）。默认 `false`，完全非交互。

- 生效范围：deploy / destroy / verify / reconfigure / upgrade / HA / 扩缩容 / 迁移；
  `prechecks` 不受影响。
- 交互：按 Enter 继续；中止按 `Ctrl+C` 再按 `a`（`pause` 不识别输入的 "no"）。
- 前提：交互 TTY。非交互环境（CI/cron）保持 `false`。
- 临时关闭：`-e winter_ops_confirm_each_role=false`。


### 0.1 关键变量对照表（手动执行时怎么取值）

表格里的 `{{ ... }}` 必须换成实际值。下表给**出厂默认值**与**当前值查看方法**——
不直接贴 `group_vars/all.yml` 的真实内容（含密钥，且该文件 gitignored）。

| 变量 | 出厂默认 | 当前值查看方法（在控制机 deploy/ 目录） |
|---|---|---|
| `repo_nginx.base_url` | `http://<repo主机>:8082` | `grep -A3 'repo_nginx:' group_vars/all.yml` |
| `site.https_port` | 443（真机 9443） | `grep -A5 '^site:' group_vars/all.yml` |
| `winter_server.port` / `listen_addr` | 8081 / 127.0.0.1 | `grep -A12 '^winter_server:' group_vars/all.yml` |
| `winter_server.env_file` / `config_file` | `/etc/winter/server.env` / `config.toml` | 同上（或 `roles/winter-server/defaults/main.yml`） |
| `postgresql.port` / `db_name` | 5432 / winter | `grep -A10 '^postgresql:' group_vars/all.yml` |
| `patroni.port` / `rest_port` | 5433 / 8008 | `grep -A6 '^patroni:' group_vars/all.yml` |
| `haproxy.listen_port` | 5434 | `grep -A4 '^haproxy:' group_vars/all.yml` |
| `etcd.client_port` / `peer_port` | 2379 / 2380 | `grep -A5 '^etcd:' group_vars/all.yml` |
| `nginx.http_port` / `https_port` | 80 / 443 | `grep -A8 '^nginx:' group_vars/all.yml` |
| `keepalived.vip` / `interface` | 空 / eth0 | `grep -A8 '^keepalived:' group_vars/all.yml` |
| `victoriametrics.ports.*` | VM 8428 / vmalert 8880 / vlogs 9428 / alertmanager 9093 / grafana 3000 | `grep -A8 '^  ports:' roles/victoriametrics/defaults/main.yml` |
| `harbor.http_port` / `version` | 80 / v2.11.0 | `grep -A8 '^harbor:' group_vars/all.yml` |
| `named.listen_port` | 53 | `grep -A6 '^named:' group_vars/all.yml` |
| `<role>.tarball` / `.rpm` | 见各 role defaults | `grep -E 'tarball\|rpm:' roles/<role>/defaults/main.yml` |
| `vault_*`（DB/JWT/VRRP/Grafana 口令） | 无默认，必须配置 | **不要打印**；用 `ansible-vault view group_vars/all.yml` |

> **取值优先级**：`-e` 运行时覆盖 > `group_vars/all.yml` 的 `<name>.*` 块 > role defaults（见姊妹篇 §0.5）。
> 手动执行前先确认有没有 `-e` 注入的临时覆盖，否则按 `all.yml` 取值会不一致。

---

## 1. 系统层

### 1.1 system-checks

- **部署什么**：无。只读 role，deploy 动作仅打印说明。
- **怎么部署**：共 1 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | System checks skipped (action is not precheck) | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 1.2 os-init

- **部署什么**：系统依赖与运维工具（17 个包，只装缺失，来自 OS 安装介质）：核心工具 python3/pip/curl/wget/chrony、网络工具 net-tools/iproute/bind-utils/nmap-ncat/tcpdump、诊断工具 lsof/sysstat/psmisc/jq、归档编辑 tar/unzip/vim-enhanced；以及 `/etc/chrony.d/winter.conf`、`/etc/chrony.conf` 的 include、启动 chronyd。
- **怎么部署**：共 10 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Confirm this is a supported distribution | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Collect installed RPM names | `shell` | `set -o pipefail`<br>`rpm -qa --qf '%{NAME}\n' | sort -u` |
| 3 | Install missing base packages | `dnf` | `dnf install -y "{{ os_init.packages | difference(os_init_installed_rpms.stdout_lines) }}"` |
| 4 | Create the chrony include directory | `file` | `mkdir -p "{{ os_init.chrony.include_dir }}"`；`chmod '0755'` |
| 5 | Render the winter chrony include file | `template` | 在控制机渲染 `chrony-winter.conf.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ os_init.chrony.include_file }}"`；`chmod '0644'` |
| 6 | Add the winter include to chrony.conf | `lineinfile` | `echo '"include {{ os_init.chrony.include_file }}"' >> "{{ os_init.chrony.config_file }}"`（先检查是否已存在） |
| 7 | Enable and start chronyd | `systemd` | `systemctl enable --now "{{ os_init.chrony.service }}"` |
| 8 | Report clock synchronization status | `command` | chronyc tracking |
| 9 | Show clock synchronization summary | `debug` | 无 shell 等价；仅打印信息到部署输出 |
| 10 | Summarize system initialization | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 1.3 podman

- **部署什么**：podman 包（从 OS repo，只装缺失）。
- **怎么部署**：共 5 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Deploy podman \| Assert enabled | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Deploy podman \| Collect installed RPM names | `shell` | `set -o pipefail`<br>`rpm -qa --qf '%{NAME}\n' | sort -u` |
| 3 | Deploy podman \| Install package if missing | `dnf` | `dnf install -y "{{ podman.package }}"` |
| 4 | Deploy podman \| Verify binary | `command` | podman --version |
| 5 | Deploy podman \| Report | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 1.4 bootstrap

- **部署什么**：winter sysctl profile、加载 `br_netfilter`、数据盘文件系统（显式开启且盘为空才格式化）、挂载点、`/etc/fstab`、挂载数据盘。
- **怎么部署**：共 12 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Confirm this is a supported distribution | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Render winter sysctl profile | `template` | 在控制机渲染 `sysctl.conf.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ bootstrap.sysctl_file }}"`；`chmod "0644"` |
| 3 | Check whether br_netfilter is loaded | `stat` | `stat /sys/module/br_netfilter` |
| 4 | Load br_netfilter module | `command` | modprobe br_netfilter |
| 5 | Apply winter sysctl profile | `command` | sysctl -p {{ bootstrap.sysctl_file }} |
| 6 | Check data device filesystem | `command` | blkid -o value -s TYPE {{ bootstrap.data_disk.device }} |
| 7 | Create filesystem on data device (only when explicitly enabled and empty) | `command` | mkfs.{{ bootstrap.data_disk.filesystem }} {{ bootstrap.data_disk.device }} |
| 8 | Ensure data mount point directory exists | `file` | `mkdir -p "{{ bootstrap.data_disk.mount_point }}"`；`chmod "0755"` |
| 9 | Persist data device in fstab | `lineinfile` | `echo '"{{ bootstrap.data_disk.device }} {{ bootstrap.data_disk.mount_point }} {{ bootstrap.data_disk.filesystem }} defaults 0 ' >> /etc/fstab`（先检查是否已存在） |
| 10 | Check whether data device is mounted | `command` | findmnt -n -o SOURCE --target {{ bootstrap.data_disk.mount_point }} |
| 11 | Mount data device | `command` | mount {{ bootstrap.data_disk.mount_point }} |
| 12 | Report bootstrap result | `debug` | 无 shell 等价；仅打印信息到部署输出 |

---

## 2. 基础设施

### 2.1 repo-nginx

- **部署什么**：nginx、SELinux 端口标签、`/var/lib/winter/www/repo` 发布目录、同步 rpm/tarball/pip、repo 站点配置、防火墙。
- **怎么部署**：共 17 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Check whether nginx is installed | `stat` | `stat /usr/sbin/nginx` |
| 2 | Install nginx for the local repository site (only if missing) | `dnf` | `dnf install -y nginx` |
| 3 | Ensure semanage is available for SELinux port labeling | `dnf` | `dnf install -y policycoreutils-python-utils` |
| 4 | Check the current SELinux label of the repo port | `shell` | semanage port -l | grep -E '[[:space:]]{{ repo_nginx.listen_port }}[[:space:]]' || true |
| 5 | Label the repo port as http_port_t under SELinux | `shell` | `set -euo pipefail`<br>`if semanage port -l | grep -qE '[[:space:]]{{ repo_nginx.listen_port }}[[:space:]]'; then`<br>`semanage port -m -t http_port_t -p tcp {{ repo_nginx.listen_port }}`<br>`else`<br>`semanage port -a -t http_port_t -p tcp {{ repo_nginx.listen_port }}`<br>`fi` |
| 6 | Reload nginx when the SELinux port label changed | `systemd` | `systemctl enable --now nginx` |
| 7 | Ensure nginx is enabled and running | `systemd` | `systemctl enable --now nginx` |
| 8 | Ensure the nginx configuration directory exists | `file` | `mkdir -p /etc/nginx/conf.d`；`chmod "0755"` |
| 9 | Create publish directory | `file` | `mkdir -p "{{ repo_nginx.root }}"`；`chmod "0755"` |
| 10 | Sync artifacts (rpm / tarball / pip) | `copy` | `cp "{{ repo_nginx.src }}/" "{{ repo_nginx.root }}/"`；`chmod preserve` |
| 11 | Gather publish statistics | `shell` | `set -o pipefail`<br>`find {{ repo_nginx.root }} -type f | wc -l`<br>`du -sh {{ repo_nginx.root }} | awk '{print $1}'` |
| 12 | Install Nginx repo site | `template` | 在控制机渲染 `repo.conf.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/nginx/conf.d/winter-repo.conf`；`chmod "0644"` |
| 13 | Validate Nginx configuration | `command` | `cmd: nginx -t` |
| 14 | Apply changes | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 15 | Allow firewall port (internal subnet only) | `shell` | `set -euo pipefail`<br>`rule='rule family=ipv4 source address={{ repo_nginx.allow_cidr }} port port={{ repo_nginx.listen_port }} protocol=tcp accept'`<br>`# Use --query-rich-rule to decide, rather than treating the --reload success as a change:`<br>`# the latter would report changed on every deploy (TC-26 requires changed=0 on the second run).`<br>`if firewall-cmd --permanent --query-rich-rule="$rule" >/dev/null 2>&1; then`<br>`echo unchanged`<br>`else`<br>`firewall-cmd --permanent --add-rich-rule="$rule" >/dev/null`<br>`firewall-cmd --reload >/dev/null`<br>`echo added`<br>`fi` |
| 16 | Self-check (local machine) | `shell` | `set -o pipefail`<br>`curl -sS --max-time 5 -o /dev/null -w "%{http_code}" "http://127.0.0.1:{{ repo_nginx.listen_port }}/"` |
| 17 | Report result | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 2.2 etcd

- **部署什么**：etcd/etcdctl 静态二进制（内部 repo）、数据目录、systemd unit、集群子网防火墙。
- **怎么部署**：共 11 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Create staging directory | `file` | `mkdir -p /var/tmp/winter-etcd`；`chmod "0755"` |
| 2 | Fetch etcd static package from internal repo | `get_url` | `curl -fsSL -o /var/tmp/winter-etcd/{{ etcd.tarball }} "{{ repo_nginx.base_url }}/{{ etcd.tarball_subdir }}/{{ etcd.tarball }}"` |
| 3 | Install binary | `unarchive` | `tar xzf /var/tmp/winter-etcd/{{ etcd.tarball }} -C /var/tmp/winter-etcd/` |
| 4 | Copy etcd / etcdctl | `copy` | `cp "/var/tmp/winter-etcd/etcd-v3.5.17-linux-amd64/{{ item }}" "{{ etcd.bin_dir }}/{{ item }}"`；`chmod "0755"` |
| 5 | Create data directory | `file` | `mkdir -p "{{ etcd.data_dir }}"`；`chown root:`；`chmod "0700"` |
| 6 | Render unit | `template` | 在控制机渲染 `etcd.service.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/systemd/system/etcd.service`；`chmod "0644"` |
| 7 | Start service and enable start on boot | `systemd` | `systemctl enable --now etcd` |
| 8 | Allow etcd ports through firewall (cluster subnet only) | `shell` | `firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address={{ etcd.firewall_cidr }} port port={{ etcd.client_port }} protocol=tcp accept' >/dev/null 2>&1`<br>`firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address={{ etcd.firewall_cidr }} port port={{ etcd.peer_port }} protocol=tcp accept' >/dev/null 2>&1`<br>`firewall-cmd --reload >/dev/null 2>&1`<br>`echo done` |
| 9 | Wait for cluster health (quorum ready) | `shell` | `set -o pipefail`<br>`target="{{ pg_healthy_target | default(pg_expected_members | default(groups['etcd'] | length)) }}"`<br>`for i in $(seq 1 60); do`<br>`started=$({{ etcd.bin_dir }}/etcdctl \`<br>`--endpoints=http://{{ hostvars[groups['etcd'] | difference((postgresql_scale | default({})).removed_nodes | default([])) | first]['inventory_hostname'] }}:{{ etcd.client_port }} \`<br>`member list 2>/dev/null | grep -c 'started')`<br>`[ "$started" -eq "$target" ] && exit 0`<br>`sleep 2`<br>`done`<br>`echo "etcd cluster did not reach $target started members within 120s" >&2`<br>`exit 1` |
| 10 | List members | `shell` | `set -o pipefail`<br>`{{ etcd.bin_dir }}/etcdctl \`<br>`--endpoints=http://{{ pg_existing_endpoint | default(ansible_host) }}:{{ etcd.client_port }} \`<br>`member list -w table` |
| 11 | Show members | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 2.3 postgresql

- **部署什么**：系统 PG 17（仅未检测到实例时安装）、数据目录、`winter` 库与应用账号、可选 tune。
- **怎么部署**：共 13 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Verify password is provided | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Detect running PostgreSQL | `shell` | `set -o pipefail`<br>`systemctl list-units --type=service --state=running --no-legend 'postgresql-*.service' \`<br>`| awk '{print $1}' | sed -E 's/^postgresql-([0-9]+)\.service$/\1/' | head -1` |
| 3 | Record detection result | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 4 | No running instance found → install (only this branch installs packages) | `include_tasks` | 无 shell 等价；加载另一个 task 文件 |
| 5 | Detect data directory | `shell` | `set -o pipefail`<br>`sudo -u postgres psql -tAc "show data_directory"` |
| 6 | Determine data directory and service name | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 7 | Ensure service is enabled and running | `systemd` | `systemctl enable --now "{{ pg_service }}"` |
| 8 | Wait for instance to accept connections | `shell` | `set -o pipefail`<br>`for i in $(seq 1 20); do`<br>`sudo -u postgres psql -tAc "select 1" >/dev/null 2>&1 && exit 0`<br>`sleep 1`<br>`done`<br>`echo "postgres not ready" >&2; exit 1` |
| 9 | Create application role (if absent) | `shell` | `set -o pipefail`<br>`exists=$(sudo -u postgres psql -tAc "SELECT 1 FROM pg_roles WHERE rolname='{{ postgresql.db_user }}'")`<br>`if [ "$exists" != "1" ]; then`<br>`sudo -u postgres psql -v ON_ERROR_STOP=1 -c \`<br>`"CREATE ROLE {{ postgresql.db_user }} LOGIN PASSWORD '{{ vault_pg_password }}'"`<br>`echo created`<br>`elif [ "{{ postgresql.force_password | bool }}" = "True" ]; then`<br>`sudo -u postgres psql -v ON_ERROR_STOP=1 -c \`<br>`"ALTER ROLE {{ postgresql.db_user }} WITH LOGIN PASSWORD '{{ vault_pg_password }}'"`<br>`echo rotated`<br>`else`<br>`echo exists`<br>`fi` |
| 10 | Create application database (if absent, owned by the application role) | `shell` | `set -o pipefail`<br>`exists=$(sudo -u postgres psql -tAc "SELECT 1 FROM pg_database WHERE datname='{{ postgresql.db_name }}'")`<br>`if [ "$exists" != "1" ]; then`<br>`sudo -u postgres createdb -O {{ postgresql.db_user }} -E UTF8 {{ postgresql.db_name }}`<br>`echo created`<br>`else`<br>`echo exists`<br>`fi` |
| 11 | Database and role listing (for verification) | `shell` | `set -o pipefail`<br>`sudo -u postgres psql -tAc "SELECT 'db='||count(*) FROM pg_database WHERE datname='{{ postgresql.db_name }}'"`<br>`sudo -u postgres psql -tAc "SELECT 'role='||count(*) FROM pg_roles WHERE rolname='{{ postgresql.db_user }}'"` |
| 12 | Tune parameters (disabled by default; requires an instance restart) | `include_tasks` | 无 shell 等价；加载另一个 task 文件 |
| 13 | Report result | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 2.4 patroni

- **部署什么**：pip3、Patroni（离线 wheel，不访问 PyPI）、`patroni.yml`、`post_bootstrap` 脚本、systemd unit、PG/REST 端口防火墙。
- **怎么部署**：共 14 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Disable system-provided PostgreSQL service (avoid competing with Patroni for the instance) | `systemd` | `systemctl enable --now "postgresql-{{ patroni.pg_major }}"` |
| 2 | Check pip3 is available (minimal systems often lack it) | `shell` | `set -o pipefail`<br>`command -v pip3 >/dev/null 2>&1 && echo present || echo missing` |
| 3 | Install python3-pip (only if missing; from OS repository) | `dnf` | `dnf install -y python3-pip` |
| 4 | Install patroni from internal repo (offline wheels, no PyPI access) | `shell` | `set -o pipefail`<br>`# python-etcd is a dependency of the etcd3 implementation in Patroni (without it Patroni only recognizes consul/kubernetes)`<br>`# This package only has an sdist, so --no-build-isolation is required; otherwise pip tries to fetch setuptools online`<br>`pip3 install --no-index --no-build-isolation \`<br>`--trusted-host $(echo {{ repo_nginx.base_url }} | sed -E 's#https?://([^:/]+).*#\1#') \`<br>`--find-links {{ repo_nginx.base_url }}/{{ patroni.pip_subdir }}/ \`<br>`patroni psycopg2-binary python-etcd 2>&1 | tail -3` |
| 5 | Create configuration directory | `file` | `mkdir -p /etc/patroni`；`chmod "0755"` |
| 6 | Create data directory (separate from the system instance) | `file` | `mkdir -p "{{ patroni.data_dir }}"`；`chown postgres:postgres`；`chmod "0700"` |
| 7 | Install patroni.yml | `template` | 在控制机渲染 `patroni.yml.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/patroni/patroni.yml`；`chmod "0600"` |
| 8 | Install post_bootstrap script (create app database on first primary) | `template` | 在控制机渲染 `post_bootstrap.sh.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/patroni/post_bootstrap.sh`；`chmod "0755"` |
| 9 | Install systemd unit | `template` | 在控制机渲染 `patroni.service.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/systemd/system/patroni.service`；`chmod "0644"` |
| 10 | Start service and enable start on boot | `systemd` | `systemctl enable --now patroni` |
| 11 | Allow PG and REST ports through firewall (cluster subnet only) | `shell` | `firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address={{ postgresql_cluster.vip_iface_cidr }} port port={{ patroni.port }} protocol=tcp accept' >/dev/null 2>&1`<br>`firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address={{ postgresql_cluster.vip_iface_cidr }} port port={{ patroni.rest_port }} protocol=tcp accept' >/dev/null 2>&1`<br>`firewall-cmd --reload >/dev/null 2>&1`<br>`echo done` |
| 12 | Wait for local node REST API to be ready | `shell` | `set -o pipefail`<br>`for i in $(seq 1 40); do`<br>`curl -s --max-time 2 http://{{ ansible_host }}:{{ patroni.rest_port }}/ | grep -q '"state"' && exit 0`<br>`sleep 3`<br>`done`<br>`echo "patroni REST not ready" >&2`<br>`exit 1` |
| 13 | Check cluster status | `shell` | `set -o pipefail`<br>`# Absolute path: Ansible ´become´ resets PATH to /sbin:/bin:/usr/sbin:/usr/bin,`<br>`# which excludes /usr/local/bin where pip3 installs patronictl.`<br>`/usr/local/bin/patronictl -c /etc/patroni/patroni.yml list 2>&1 | head -8` |
| 14 | Show cluster status | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 2.5 haproxy

- **部署什么**：HAProxy RPM（本地安装）、配置、SELinux 标签、入口端口防火墙。
- **怎么部署**：共 13 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Check if already installed | `stat` | `stat /usr/sbin/haproxy` |
| 2 | Fetch RPM from internal repo | `get_url` | `curl -fsSL -o /var/tmp/{{ haproxy.rpm }} "{{ repo_nginx.base_url }}/{{ haproxy.rpm_subdir }}/{{ haproxy.rpm }}"` |
| 3 | Install locally (no remote repository access) | `shell` | `set -o pipefail`<br>`dnf -y --disablerepo='*' --nogpgcheck install /var/tmp/{{ haproxy.rpm }}` |
| 4 | Install configuration | `template` | 在控制机渲染 `haproxy.cfg.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ haproxy.config }}"`；`chmod "0644"` |
| 5 | Validate configuration | `command` | `cmd: haproxy -c -f {{ haproxy.config }}` |
| 6 | Ensure semanage is available (needed to label non-standard ports under SELinux) | `dnf` | `dnf install -y policycoreutils-python-utils` |
| 7 | Label the entry port's SELinux type | `shell` | `set -o pipefail`<br>`semanage port -a -t http_port_t -p tcp {{ haproxy.listen_port }} 2>/dev/null \`<br>`|| semanage port -m -t http_port_t -p tcp {{ haproxy.listen_port }}`<br>`semanage port -l | grep "{{ haproxy.listen_port }}"` |
| 8 | Allow haproxy to connect to any port (SELinux outbound restriction) | `shell` | `set -o pipefail`<br>`if [ "$(getsebool haproxy_connect_any | awk '{print $3}')" != "on" ]; then`<br>`setsebool -P haproxy_connect_any on && echo changed`<br>`else`<br>`echo unchanged`<br>`fi` |
| 9 | Start service and enable start on boot | `systemd` | `systemctl enable --now haproxy` |
| 10 | Apply configuration changes | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 11 | Allow entry port through firewall (cluster subnet and localhost only) | `shell` | `firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address={{ postgresql_cluster.vip_iface_cidr }} port port={{ haproxy.listen_port }} protocol=tcp accept' >/dev/null 2>&1`<br>`firewall-cmd --reload >/dev/null 2>&1`<br>`echo done` |
| 12 | Verify entry point points to primary (query current primary identity) | `shell` | `set -o pipefail`<br>`PGPASSWORD='{{ vault_pg_password }}' psql -h 127.0.0.1 -p {{ haproxy.listen_port }} \`<br>`-U {{ patroni.app_user }} -d {{ patroni.app_db }} -tAc "select inet_server_addr()||':'||inet_server_port()"` |
| 13 | Show conclusion | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 2.6 nginx

- **部署什么**：nginx、SELinux 反向代理放行、防火墙、站点目录、自签证书（仅首次）、占位首页、`winter.conf`、健康检查端点。
- **怎么部署**：共 13 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Check whether nginx is installed | `stat` | `stat /usr/sbin/nginx` |
| 2 | Install nginx (only if missing) | `dnf` | `dnf install -y nginx` |
| 3 | Allow nginx to connect to reverse-proxy upstreams under SELinux | `shell` | `set -euo pipefail`<br>`if getsebool httpd_can_network_connect 2>/dev/null | grep -q ' on$'; then`<br>`echo already-on`<br>`else`<br>`setsebool -P httpd_can_network_connect on`<br>`echo enabled`<br>`fi` |
| 4 | Allow HTTP and HTTPS entry ports through firewall (cluster subnet only) | `shell` | `set -o pipefail`<br>`cidr="{{ postgresql_cluster.vip_iface_cidr | default('192.168.0.0/16') }}"`<br>`for p in {{ nginx.http_port }} {{ nginx.https_port }}; do`<br>`firewall-cmd --permanent --add-rich-rule="rule family=ipv4 source address=$cidr port port=$p protocol=tcp accept" >/dev/null 2>&1 || true`<br>`done`<br>`firewall-cmd --reload >/dev/null 2>&1 || true`<br>`echo done` |
| 5 | Create site directories | `file` | `mkdir -p "{{ item }}"`；`chmod "0755"` |
| 6 | Generate self-signed certificate (first run only, leave existing untouched) | `shell` | `set -o pipefail`<br>`openssl req -x509 -nodes -newkey rsa:2048 -days {{ nginx.tls_days }} \`<br>`-subj "/CN={{ nginx.server_name }}" \`<br>`-addext "subjectAltName=DNS:{{ nginx.server_name }}" \`<br>`-keyout {{ nginx.tls_dir }}/server.key \`<br>`-out {{ nginx.tls_dir }}/server.crt` |
| 7 | Set certificate private key permissions | `file` | `touch "{{ nginx.tls_dir }}/server.key"`；`chmod "0600"` |
| 8 | Install placeholder homepage (accessible before the Server is up) | `copy` | `cp <src> "{{ nginx.doc_root }}/index.html"`；`chmod "0644"` |
| 9 | Install site configuration | `template` | 在控制机渲染 `winter.conf.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ nginx.conf_path }}"`；`chmod "0644"` |
| 10 | Validate full configuration | `command` | `cmd: nginx -t` |
| 11 | Apply changes immediately (do not defer handlers to end of play) | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 12 | Verify health check endpoint | `shell` | `set -o pipefail`<br>`curl -ksS --max-time 5 -H "Host: {{ nginx.server_name }}" \`<br>`"https://127.0.0.1:{{ nginx.https_port }}/healthz"` |
| 13 | Print summary | `debug` | 无 shell 等价；仅打印信息到部署输出 |

---

## 3. 监控栈

### 3.1 victoriametrics

- **部署什么**：5 组件二进制、服务账号、数据/配置/规则目录、Alertmanager 配置、vmalert rules、Grafana 配置/数据源、systemd unit。
- **怎么部署**：共 20 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Validate Grafana admin password (do not generate a default weak password) | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Compute enabled components | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 3 | Create service account (non-root) | `user` | `useradd -r -s /sbin/nologin "{{ victoriametrics.run_user }}"` |
| 4 | Make the shared /etc/winter parent traversable by all winter service accounts | `file` | `mkdir -p "{{ victoriametrics.config_dir | dirname }}"`；`chmod "0755"` |
| 5 | Create data / config / rules / staging directories | `file` | `mkdir -p "{{ item }}"`；`chown "{{ victoriametrics.run_user }}":"{{ victoriametrics.run_user }}"`；`chmod "0750"` |
| 6 | Create extraction directory for each component | `file` | `mkdir -p "/var/tmp/winter-observability/{{ item.key }}"`；`chmod "0755"` |
| 7 | Fetch static packages from internal repo (ADR-15 install channel) | `get_url` | `curl -fsSL -o "/var/tmp/winter-observability/{{ item.value.tarball }}" "{{ repo_nginx.base_url }}/{{ victoriametrics.tarball_subdir }}/{{ item.value.tarball }}"` |
| 8 | Extract single-file binary components | `unarchive` | `tar xzf "/var/tmp/winter-observability/{{ item.value.tarball }}" -C "/var/tmp/winter-observability/{{ item.key }}"` |
| 9 | Mark as extracted (marker changes with tarball version) | `copy` | `cp <src> "/var/tmp/winter-observability/{{ item.key }}/.unpacked-{{ item.value.tarball }}"`；`chmod "0644"` |
| 10 | Install single-file binaries (do not overwrite if unchanged) | `shell` | `set -euo pipefail`<br>`src=$(find "/var/tmp/winter-observability/{{ item.key }}" -type f -name "{{ item.value.binary }}" -print -quit)`<br>`test -n "$src"`<br>`dst="{{ victoriametrics.bin_dir }}/{{ item.value.binary }}"`<br>`if [ ! -x "$dst" ] || ! cmp -s "$src" "$dst"; then`<br>`install -m 0755 "$src" "$dst"`<br>`echo installed`<br>`else`<br>`echo unchanged`<br>`fi` |
| 11 | Install Grafana directory (includes frontend static assets, needs the whole directory) | `unarchive` | `tar xzf "/var/tmp/winter-observability/{{ victoriametrics.components.grafana.tarball }}" -C "{{ victoriametrics.components.grafana.install_dir }}"` |
| 12 | Render Alertmanager configuration | `template` | 在控制机渲染 `alertmanager.yml.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ victoriametrics.config_dir }}/alertmanager.yml"`；`chmod "0640"` |
| 13 | Render vmalert rules (M0 placeholder) | `template` | 在控制机渲染 `rules.yml.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ victoriametrics.config_dir }}/rules/platform.yml"`；`chmod "0640"` |
| 14 | Render Grafana configuration (includes admin password, mode 0640) | `template` | 在控制机渲染 `grafana.ini.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ victoriametrics.config_dir }}/grafana.ini"`；`chmod "0640"` |
| 15 | Render default datasource (VictoriaMetrics) | `template` | 在控制机渲染 `datasource.yml.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ victoriametrics.config_dir }}/grafana/provisioning/datasources/victoriametrics.yml"`；`chmod "0640"` |
| 16 | Render systemd unit | `template` | 在控制机渲染 `unit.service.j2`（替换 Jinja 变量）→ 传到目标机 `"/etc/systemd/system/winter-{{ item.key }}.service"`；`chmod "0644"` |
| 17 | Apply configuration changes (restart first) | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 18 | Start and enable on boot | `systemd` | `systemctl enable --now "winter-{{ item.key }}"` |
| 19 | Wait for components to be healthy | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ victoriametrics.listen_addr }}:{{ item.value.port }}{{ item.value.health_path }}"` |
| 20 | Print summary | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 3.2 vmalert

- **部署什么**：vmalert 二进制、告警规则、systemd unit。
- **怎么部署**：共 13 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Deploy vmalert \| Resolve component config | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 2 | Deploy vmalert \| Assert enabled | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Deploy vmalert \| Ensure service account | `user` | `useradd -r -s /sbin/nologin "{{ victoriametrics.run_user }}"` |
| 4 | Deploy vmalert \| Ensure service account and directories | `file` | `mkdir -p "{{ item }}"`；`chown "{{ victoriametrics.run_user }}":"{{ victoriametrics.run_user }}"`；`chmod "0750"` |
| 5 | Deploy vmalert \| Fetch tarball | `get_url` | `curl -fsSL -o "/var/tmp/winter-observability/{{ comp.tarball }}" "{{ repo_nginx.base_url }}/{{ victoriametrics.tarball_subdir }}/{{ comp.tarball }}"` |
| 6 | Deploy vmalert \| Extract binary | `unarchive` | `tar xzf "/var/tmp/winter-observability/{{ comp.tarball }}" -C /var/tmp/winter-observability/vmalert` |
| 7 | Deploy vmalert \| Mark extracted | `copy` | `cp <src> "/var/tmp/winter-observability/vmalert/.unpacked-{{ comp.tarball }}"`；`chmod "0644"` |
| 8 | Deploy vmalert \| Install binary if changed | `shell` | `set -euo pipefail`<br>`src=$(find /var/tmp/winter-observability/vmalert -type f -name '{{ comp.binary }}' -print -quit)`<br>`test -n "$src"`<br>`dst="{{ victoriametrics.bin_dir }}/{{ comp.binary }}"`<br>`if [ ! -x "$dst" ] || ! cmp -s "$src" "$dst"; then`<br>`install -m 0755 "$src" "$dst"`<br>`echo installed`<br>`else`<br>`echo unchanged`<br>`fi` |
| 9 | Deploy vmalert \| Render alert rules | `template` | 在控制机渲染 `rules.yml.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ victoriametrics.config_dir }}/rules/platform.yml"`；`chmod "0640"` |
| 10 | Deploy vmalert \| Render systemd unit | `template` | 在控制机渲染 `unit.service.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/systemd/system/winter-vmalert.service`；`chmod "0644"` |
| 11 | Deploy vmalert \| Apply handlers | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 12 | Deploy vmalert \| Start and enable | `systemd` | `systemctl enable --now winter-vmalert` |
| 13 | Deploy vmalert \| Wait for health | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ victoriametrics.listen_addr }}:{{ comp.port }}{{ comp.health_path }}"` |

### 3.3 victorialogs

- **部署什么**：victorialogs 二进制、systemd unit。
- **怎么部署**：共 12 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Deploy victorialogs \| Resolve component config | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 2 | Deploy victorialogs \| Assert enabled | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Deploy victorialogs \| Ensure service account | `user` | `useradd -r -s /sbin/nologin "{{ victoriametrics.run_user }}"` |
| 4 | Deploy victorialogs \| Ensure service account and directories | `file` | `mkdir -p "{{ item }}"`；`chown "{{ victoriametrics.run_user }}":"{{ victoriametrics.run_user }}"`；`chmod "0750"` |
| 5 | Deploy victorialogs \| Fetch tarball | `get_url` | `curl -fsSL -o "/var/tmp/winter-observability/{{ comp.tarball }}" "{{ repo_nginx.base_url }}/{{ victoriametrics.tarball_subdir }}/{{ comp.tarball }}"` |
| 6 | Deploy victorialogs \| Extract binary | `unarchive` | `tar xzf "/var/tmp/winter-observability/{{ comp.tarball }}" -C /var/tmp/winter-observability/victorialogs` |
| 7 | Deploy victorialogs \| Mark extracted | `copy` | `cp <src> "/var/tmp/winter-observability/victorialogs/.unpacked-{{ comp.tarball }}"`；`chmod "0644"` |
| 8 | Deploy victorialogs \| Install binary if changed | `shell` | `set -euo pipefail`<br>`src=$(find /var/tmp/winter-observability/victorialogs -type f -name '{{ comp.binary }}' -print -quit)`<br>`test -n "$src"`<br>`dst="{{ victoriametrics.bin_dir }}/{{ comp.binary }}"`<br>`if [ ! -x "$dst" ] || ! cmp -s "$src" "$dst"; then`<br>`install -m 0755 "$src" "$dst"`<br>`echo installed`<br>`else`<br>`echo unchanged`<br>`fi` |
| 9 | Deploy victorialogs \| Render systemd unit | `template` | 在控制机渲染 `unit.service.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/systemd/system/winter-victorialogs.service`；`chmod "0644"` |
| 10 | Deploy victorialogs \| Apply handlers | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 11 | Deploy victorialogs \| Start and enable | `systemd` | `systemctl enable --now winter-victorialogs` |
| 12 | Deploy victorialogs \| Wait for health | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ victoriametrics.listen_addr }}:{{ comp.port }}{{ comp.health_path }}"` |

### 3.4 alertmanager

- **部署什么**：alertmanager 二进制、配置、systemd unit。
- **怎么部署**：共 13 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Deploy alertmanager \| Resolve component config | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 2 | Deploy alertmanager \| Assert enabled | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Deploy alertmanager \| Ensure service account | `user` | `useradd -r -s /sbin/nologin "{{ victoriametrics.run_user }}"` |
| 4 | Deploy alertmanager \| Ensure service account and directories | `file` | `mkdir -p "{{ item }}"`；`chown "{{ victoriametrics.run_user }}":"{{ victoriametrics.run_user }}"`；`chmod "0750"` |
| 5 | Deploy alertmanager \| Fetch tarball | `get_url` | `curl -fsSL -o "/var/tmp/winter-observability/{{ comp.tarball }}" "{{ repo_nginx.base_url }}/{{ victoriametrics.tarball_subdir }}/{{ comp.tarball }}"` |
| 6 | Deploy alertmanager \| Extract binary | `unarchive` | `tar xzf "/var/tmp/winter-observability/{{ comp.tarball }}" -C /var/tmp/winter-observability/alertmanager` |
| 7 | Deploy alertmanager \| Mark extracted | `copy` | `cp <src> "/var/tmp/winter-observability/alertmanager/.unpacked-{{ comp.tarball }}"`；`chmod "0644"` |
| 8 | Deploy alertmanager \| Install binary if changed | `shell` | `set -euo pipefail`<br>`src=$(find /var/tmp/winter-observability/alertmanager -type f -name '{{ comp.binary }}' -print -quit)`<br>`test -n "$src"`<br>`dst="{{ victoriametrics.bin_dir }}/{{ comp.binary }}"`<br>`if [ ! -x "$dst" ] || ! cmp -s "$src" "$dst"; then`<br>`install -m 0755 "$src" "$dst"`<br>`echo installed`<br>`else`<br>`echo unchanged`<br>`fi` |
| 9 | Deploy alertmanager \| Render config | `template` | 在控制机渲染 `alertmanager.yml.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ victoriametrics.config_dir }}/alertmanager.yml"`；`chmod "0640"` |
| 10 | Deploy alertmanager \| Render systemd unit | `template` | 在控制机渲染 `unit.service.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/systemd/system/winter-alertmanager.service`；`chmod "0644"` |
| 11 | Deploy alertmanager \| Apply handlers | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 12 | Deploy alertmanager \| Start and enable | `systemd` | `systemctl enable --now winter-alertmanager` |
| 13 | Deploy alertmanager \| Wait for health | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ victoriametrics.listen_addr }}:{{ comp.port }}{{ comp.health_path }}"` |

### 3.5 grafana

- **部署什么**：Grafana 整目录（含前端静态资源）、配置、数据源、systemd unit。
- **怎么部署**：共 12 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Deploy grafana \| Resolve component config | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 2 | Deploy grafana \| Assert enabled | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Deploy grafana \| Ensure service account | `user` | `useradd -r -s /sbin/nologin "{{ victoriametrics.run_user }}"` |
| 4 | Deploy grafana \| Ensure service account and directories | `file` | `mkdir -p "{{ item }}"`；`chown "{{ victoriametrics.run_user }}":"{{ victoriametrics.run_user }}"`；`chmod "0750"` |
| 5 | Deploy grafana \| Fetch tarball | `get_url` | `curl -fsSL -o "/var/tmp/winter-observability/{{ comp.tarball }}" "{{ repo_nginx.base_url }}/{{ victoriametrics.tarball_subdir }}/{{ comp.tarball }}"` |
| 6 | Deploy grafana \| Install directory | `unarchive` | `tar xzf "/var/tmp/winter-observability/{{ comp.tarball }}" -C "{{ comp.install_dir }}"` |
| 7 | Deploy grafana \| Render config | `template` | 在控制机渲染 `grafana.ini.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ victoriametrics.config_dir }}/grafana.ini"`；`chmod "0640"` |
| 8 | Deploy grafana \| Render datasource | `template` | 在控制机渲染 `datasource.yml.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ victoriametrics.config_dir }}/grafana/provisioning/datasources/victoriametrics.yml"`；`chmod "0640"` |
| 9 | Deploy grafana \| Render systemd unit | `template` | 在控制机渲染 `unit.service.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/systemd/system/winter-grafana.service`；`chmod "0644"` |
| 10 | Deploy grafana \| Apply handlers | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 11 | Deploy grafana \| Start and enable | `systemd` | `systemctl enable --now winter-grafana` |
| 12 | Deploy grafana \| Wait for health | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ victoriametrics.listen_addr }}:{{ comp.port }}{{ comp.health_path }}"` |

---

## 4. 应用与网络

### 4.1 winter-server

- **部署什么**：Go 二进制、`/etc/winter/server.env`（密钥 0640）、`/etc/winter/config.toml`（运维参数 0640）、systemd unit（带 `WINTER_CONFIG`）、防火墙、SELinux 标签。
- **怎么部署**：共 19 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Bind this Server replica to its internal address | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 2 | Validate deployment passwords are complete (fail explicitly if any is missing, do not generate weak passwords) | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Detect whether the HAProxy PG entry point is active on this host | `shell` | `systemctl is-active haproxy 2>/dev/null | grep -q '^active$'` |
| 4 | Decide whether this Server uses the HAProxy DB entry point | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 5 | Derive the database endpoint for this Server | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 6 | Create service account | `user` | `useradd -r -s /sbin/nologin "{{ winter_server.run_user }}"` |
| 7 | Create config and staging directories | `file` | `mkdir -p "{{ item.path }}"`；`chown "{{ item.owner | default('root') }}":"{{ item.owner | default('root') }}"`；`chmod "{{ item.mode }}"` |
| 8 | Fetch Server binary from internal repo | `get_url` | `curl -fsSL -o "/var/tmp/winter-server/winter-server.new" "{{ repo_nginx.base_url }}/{{ winter_server.bin_subdir }}/{{ winter_server.artifact }}"` |
| 9 | Install binary (skip if unchanged; same-directory mv avoids ETXTBSY) | `shell` | `set -euo pipefail`<br>`src=/var/tmp/winter-server/winter-server.new`<br>`dst={{ winter_server.bin_dir }}/{{ winter_server.artifact }}`<br>`if [ -x "$dst" ] && cmp -s "$src" "$dst"; then`<br>`echo unchanged`<br>`else`<br>`# Copy to the target directory first, then replace atomically: keep the source file so get_url stays idempotent,`<br>`# and do not write directly to the running binary (which would trigger ETXTBSY).`<br>`cp "$src" "$dst.new"`<br>`chmod 0755 "$dst.new"`<br>`mv "$dst.new" "$dst"`<br>`echo installed`<br>`fi` |
| 10 | Render environment file (contains passwords, 0640) | `template` | 在控制机渲染 `server.env.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ winter_server.env_file }}"`；`chmod "0640"` |
| 11 | Render config file (non-sensitive runtime settings, 0640) | `template` | 在控制机渲染 `config.toml.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ winter_server.config_file }}"`；`chmod "0640"` |
| 12 | Render systemd unit | `template` | 在控制机渲染 `winter-server.service.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/systemd/system/winter-server.service`；`chmod "0644"` |
| 13 | Apply changes (restart first) | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 14 | Start and enable on boot | `systemd` | `systemctl enable --now winter-server` |
| 15 | Allow Server port through firewall on the cluster subnet | `shell` | `firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address={{ postgresql_cluster.vip_iface_cidr }} port port={{ winter_server.port }} protocol=tcp accept' >/dev/null 2>&1`<br>`firewall-cmd --reload >/dev/null 2>&1`<br>`echo done` |
| 16 | Ensure semanage is available for SELinux port labeling | `dnf` | `dnf install -y policycoreutils-python-utils` |
| 17 | Label the Server port as http_port_t under SELinux | `shell` | `set -euo pipefail`<br>`if semanage port -l -t http_port_t | grep -qE '[[:space:]]{{ winter_server.port }}([[:space:]]|$)'; then`<br>`echo already-labeled`<br>`elif semanage port -l | grep -qE '[[:space:]]{{ winter_server.port }}([[:space:]]|$)'; then`<br>`semanage port -m -t http_port_t -p tcp {{ winter_server.port }}`<br>`echo relabeled`<br>`else`<br>`semanage port -a -t http_port_t -p tcp {{ winter_server.port }}`<br>`echo labeled`<br>`fi` |
| 18 | Wait for /healthz | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ winter_server.listen_addr }}:{{ winter_server.port }}/healthz"` |
| 19 | Print summary | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 4.2 harbor

- **部署什么**：目录、数据卷（builtin）或 NFS 挂载（external）、`harbor.yml`、加载镜像、`docker-compose up -d`。
- **怎么部署**：共 18 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Bind this Harbor replica to its internal address | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 2 | Validate Harbor prerequisites | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Validate Harbor external-mode prerequisites | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 4 | Check docker-compose is available | `command` | {{ harbor.compose_command }} version |
| 5 | Fail with an actionable message when docker-compose is missing | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 6 | Create Harbor directories | `file` | `mkdir -p "{{ item }}"`；`chmod "0755"` |
| 7 | Create the local data volume (builtin mode) | `file` | `mkdir -p "{{ harbor.local_volume | default(harbor.data_dir + '/data') }}"`；`chmod "0755"` |
| 8 | Create the NFS mount point (external mode) | `file` | `mkdir -p "{{ harbor.storage.mount_point }}"`；`chmod "0755"` |
| 9 | Persist the NFS share in fstab (external mode) | `lineinfile` | `echo '"{{ harbor.storage.nfs_server }}:{{ harbor.storage.nfs_path }} {{ harbor.storage.mount_point }} nfs {{ harbor.storage.op' >> /etc/fstab`（先检查是否已存在） |
| 10 | Mount the shared NFS storage (external mode) | `shell` | `set -euo pipefail`<br>`if ! findmnt -T "{{ harbor.storage.mount_point }}" >/dev/null 2>&1; then`<br>`mount -t nfs -o "{{ harbor.storage.options }}" \`<br>`"{{ harbor.storage.nfs_server }}:{{ harbor.storage.nfs_path }}" \`<br>`"{{ harbor.storage.mount_point }}"`<br>`echo mounted`<br>`else`<br>`echo already-mounted`<br>`fi` |
| 11 | Fetch the Harbor offline installer from the internal repo | `get_url` | `curl -fsSL -o "{{ harbor.staging_dir }}/{{ harbor.tarball }}" "{{ repo_nginx.base_url }}/{{ harbor.tarball_subdir }}/{{ harbor.tarball }}"` |
| 12 | Extract the Harbor offline installer | `unarchive` | `tar xzf "{{ harbor.staging_dir }}/{{ harbor.tarball }}" -C "{{ harbor.install_dir }}"` |
| 13 | Render harbor.yml (external DB / Redis / shared storage) | `template` | 在控制机渲染 `harbor.yml.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ harbor.install_dir }}/harbor.yml"`；`chmod "0640"` |
| 14 | Load the bundled Harbor images into the local Docker daemon | `shell` | `set -euo pipefail`<br>`if docker image inspect "goharbor/prepare:{{ harbor.version }}" >/dev/null 2>&1; then`<br>`echo already-loaded`<br>`else`<br>`# harbor.version already carries the 'v' prefix (v2.11.0); archive is harbor.v2.11.0.tar.gz`<br>`docker load -i "{{ harbor.install_dir }}/harbor.{{ harbor.version }}.tar.gz"`<br>`echo loaded`<br>`fi` |
| 15 | Prepare and start Harbor | `shell` | `set -euo pipefail`<br>`cd "{{ harbor.install_dir }}"`<br>`./prepare`<br>`{{ harbor.compose_command }} up -d` |
| 16 | Wait for the Harbor health endpoint | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ harbor.bind_addr }}:{{ harbor.http_port }}{{ harbor.health_path }}"` |
| 17 | Print Harbor summary (builtin mode) | `debug` | 无 shell 等价；仅打印信息到部署输出 |
| 18 | Print Harbor summary (external mode) | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 4.3 named

- **部署什么**：BIND 9、主从 zone、`named.conf`、A 记录（含 VIP）、systemd-resolved 让出 53、防火墙。
- **怎么部署**：共 28 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Assert DNS is enabled | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Derive DNS server role from inventory groups | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 3 | Derive DNS master addresses | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 4 | Derive DNS slave addresses | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 5 | Derive VIP A records | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 6 | Derive DNS query access list | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 7 | Compute a stable zone serial from the published records | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 8 | Free the DNS port from the systemd-resolved stub listener | `` | 见 role 源码（``） |
| 9 | Check whether systemd-resolved holds the DNS port | `shell` | ss -H -lntup '( sport = :{{ named.listen_port }} )' | grep -q 'systemd-resolve' && echo in_use || echo free |
| 10 | Ensure the systemd-resolved drop-in directory exists | `file` | `mkdir -p /etc/systemd/resolved.conf.d`；`chown root:root`；`chmod '0755'` |
| 11 | Install the systemd-resolved drop-in that disables its stub listener | `copy` | `cp <src> /etc/systemd/resolved.conf.d/winter-dns.conf`；`chmod '0644'` |
| 12 | Restart systemd-resolved so it releases the DNS port | `systemd` | `systemctl enable --now systemd-resolved`；变更配置后 `systemctl restart systemd-resolved` |
| 13 | Install BIND 9 packages from configured repositories | `dnf` | `dnf install -y "{{ named.packages }}"` |
| 14 | Create the local RPM staging directory | `file` | `mkdir -p /var/tmp/winter-dns`；`chmod '0755'` |
| 15 | Download BIND 9 RPMs from the internal repo | `get_url` | `curl -fsSL -o "/var/tmp/winter-dns/{{ item }}" "{{ repo_nginx.base_url }}/{{ named.rpm_subdir }}/{{ item }}"` |
| 16 | Install BIND 9 from local RPMs | `dnf` | `dnf install -y /var/tmp/winter-dns/*.rpm` |
| 17 | Create the zone directory | `file` | `mkdir -p "{{ named.zone_dir }}"`；`chown named:named`；`chmod '0755'` |
| 18 | Create the slave zone directory | `file` | `mkdir -p "{{ named.zone_dir }}/slaves"`；`chown named:named`；`chmod '0770'` |
| 19 | Render named.conf | `template` | 在控制机渲染 `named.conf.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ named.config_file }}"`；`chmod '0640'` |
| 20 | Render the master zone file | `template` | 在控制机渲染 `zone.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ named.zone_dir }}/{{ named.domain }}.zone"`；`chmod '0644'` |
| 21 | Apply pending named restarts before verification | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 22 | Validate the named configuration | `command` | named-checkconf {{ named.config_file }} |
| 23 | Ensure named is enabled and running | `systemd` | `systemctl enable --now "{{ named.service }}"` |
| 24 | Open the DNS port in the firewall (TCP) | `command` | firewall-cmd --permanent --add-port={{ named.listen_port }}/tcp |
| 25 | Open the DNS port in the firewall (UDP) | `command` | firewall-cmd --permanent --add-port={{ named.listen_port }}/udp |
| 26 | Reload the firewall when rules changed | `command` | firewall-cmd --reload |
| 27 | Verify local DNS resolution | `command` | dig +short @127.0.0.1 {{ named.domain }} A |
| 28 | Summarize DNS deployment | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 4.4 winter-agent

- **部署什么**：服务账号、目录、CA/私钥/证书（或本地生成 CSR）、二进制、env、unit、sudo 白名单。
- **怎么部署**：共 23 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Confirm Agent scaling is enabled | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Validate Agent configuration | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Verify CA certificate exists on the control machine | `stat` | `stat "{{ winter_agent.cert.ca_source }}"` |
| 4 | Fail with an actionable message when the CA is missing | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 5 | Verify Agent artifact is published in the internal repo | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "{{ repo_nginx.base_url }}/{{ winter_agent.bin_subdir }}/{{ winter_agent.artifact }}"` |
| 6 | Create Agent service account | `user` | `useradd -r -s /sbin/nologin "{{ winter_agent.run_user }}"` |
| 7 | Create Agent directories | `file` | `mkdir -p "{{ item.path }}"`；`chown "{{ winter_agent.run_user }}":"{{ winter_agent.run_user }}"`；`chmod "{{ item.mode }}"` |
| 8 | Install CA certificate on the node | `copy` | `cp "{{ winter_agent.cert.ca_source }}" "{{ winter_agent.cert.dir }}/{{ winter_agent.cert.ca }}"`；`chmod "0644"` |
| 9 | Install pre-issued private key | `copy` | `cp "{{ winter_agent.cert.preissued_key_source }}" "{{ winter_agent.cert.dir }}/{{ winter_agent.cert.key }}"`；`chmod "0600"` |
| 10 | Install pre-issued certificate | `copy` | `cp "{{ winter_agent.cert.preissued_cert_source }}" "{{ winter_agent.cert.dir }}/{{ winter_agent.cert.cert }}"`；`chmod "0644"` |
| 11 | Generate private key locally on the node | `command` | openssl genrsa -out {{ winter_agent.cert.dir }}/{{ winter_agent.cert.key }} {{ winter_agent.cert.key_bits }} |
| 12 | Set private key ownership and mode | `file` | `touch "{{ winter_agent.cert.dir }}/{{ winter_agent.cert.key }}"`；`chmod "0600"` |
| 13 | Generate CSR with node identity (private key stays on the node) | `command` | >- |
| 14 | Fetch Agent binary from internal repo | `get_url` | `curl -fsSL -o "/var/tmp/winter-agent/{{ winter_agent.artifact }}.new" "{{ repo_nginx.base_url }}/{{ winter_agent.bin_subdir }}/{{ winter_agent.artifact }}"` |
| 15 | Install binary (same-directory mv avoids ETXTBSY) | `shell` | `set -euo pipefail`<br>`src=/var/tmp/winter-agent/{{ winter_agent.artifact }}.new`<br>`dst={{ winter_agent.bin_dir }}/{{ winter_agent.artifact }}`<br>`if [ -x "$dst" ] && cmp -s "$src" "$dst"; then`<br>`echo unchanged`<br>`else`<br>`cp "$src" "$dst.new"`<br>`chmod 0755 "$dst.new"`<br>`mv "$dst.new" "$dst"`<br>`echo installed`<br>`fi` |
| 16 | Render Agent environment file | `template` | 在控制机渲染 `winter_agent.env.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ winter_agent.env_file }}"`；`chmod "0640"` |
| 17 | Render systemd unit | `template` | 在控制机渲染 `winter-agent.service.j2`（替换 Jinja 变量）→ 传到目标机 `/etc/systemd/system/winter-agent.service`；`chmod "0644"` |
| 18 | Render sudo whitelist | `template` | 在控制机渲染 `sudoers.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ winter_agent.sudo.file }}"`；`chmod "0440"` |
| 19 | Check whether a certificate has been issued | `stat` | `stat "{{ winter_agent.cert.dir }}/{{ winter_agent.cert.cert }}"` |
| 20 | Apply changes (restart only when a certificate exists) | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 21 | Start and enable Agent | `systemd` | `systemctl enable --now winter-agent` |
| 22 | Verify Agent service is active | `command` | systemctl is-active winter-agent |
| 23 | Report enrollment state | `debug` | 无 shell 等价；仅打印信息到部署输出 |

---

## 5. HA / LVS

### 5.1 keepalived

- **部署什么**：keepalived、`ip_vs` 模块、健康检查脚本（Nginx/LVS）、`keepalived.conf`、unit。
- **怎么部署**：共 13 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Validate Keepalived configuration | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Validate LVS load balancing configuration | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Check whether ip_vs is loaded | `stat` | `stat /sys/module/ip_vs` |
| 4 | Load the ip_vs kernel module | `command` | modprobe ip_vs |
| 5 | Check whether keepalived is installed | `stat` | `stat /usr/sbin/keepalived` |
| 6 | Install keepalived (only if missing) | `dnf` | `dnf install -y keepalived` |
| 7 | Create keepalived configuration directory | `file` | `mkdir -p /etc/keepalived`；`chmod "0755"` |
| 8 | Install the Nginx health-check script | `template` | 在控制机渲染 `check_nginx.sh.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ keepalived.check_script }}"`；`chmod "0755"` |
| 9 | Install the LVS health-check script | `template` | 在控制机渲染 `check_lvs.sh.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ keepalived.lvs_check_script }}"`；`chmod "0755"` |
| 10 | Render keepalived configuration | `template` | 在控制机渲染 `keepalived.conf.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ keepalived.config_path }}"`；`chmod "0644"` |
| 11 | Apply configuration changes | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 12 | Start and enable keepalived | `systemd` | `systemctl enable --now "{{ keepalived.service }}"` |
| 13 | Print Keepalived summary | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 5.2 lvs-director

- **部署什么**：发现 RealServer/VRRP peer、强制 LVS 模式、keepalived + LVS 配置、健康检查脚本。
- **怎么部署**：共 16 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Discover LVS RealServer addresses from [lvs-realserver] | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 2 | Discover LVS Directors and VRRP peers from [lvs-director] | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 3 | Fail if fewer than two RealServers are configured | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 4 | Force LVS mode and inject discovered RealServers | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 5 | Validate Keepalived configuration | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 6 | Validate LVS load balancing configuration | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 7 | Check whether ip_vs is loaded | `stat` | `stat /sys/module/ip_vs` |
| 8 | Load the ip_vs kernel module | `command` | modprobe ip_vs |
| 9 | Check whether keepalived is installed | `stat` | `stat /usr/sbin/keepalived` |
| 10 | Install keepalived (only if missing) | `dnf` | `dnf install -y keepalived` |
| 11 | Create keepalived configuration directory | `file` | `mkdir -p /etc/keepalived`；`chmod "0755"` |
| 12 | Install the LVS health-check script | `template` | 在控制机渲染 `check_lvs.sh.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ keepalived.lvs_check_script }}"`；`chmod "0755"` |
| 13 | Render keepalived configuration | `template` | 在控制机渲染 `keepalived.conf.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ keepalived.config_path }}"`；`chmod "0644"` |
| 14 | Apply configuration changes | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 15 | Start and enable keepalived | `systemd` | `systemctl enable --now "{{ keepalived.service }}"` |
| 16 | Print Keepalived summary | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 5.3 lvs-realserver

- **部署什么**：ARP 抑制 sysctl、loopback VIP helper 脚本 + unit、启动 VIP 服务。
- **怎么部署**：共 10 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Force LVS mode for this RealServer | `set_fact` | 无 shell 等价；这是 Ansible 内部变量计算（阅读赋值表达式） |
| 2 | Validate LVS real server configuration | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 3 | Configure ARP suppression for LVS/DR | `template` | 在控制机渲染 `sysctl.conf.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ lvs_realserver.sysctl_path }}"`；`chmod "0644"` |
| 4 | Apply sysctl changes immediately | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 5 | Install the loopback VIP helper script | `template` | 在控制机渲染 `winter-lvs-vip.sh.j2`（替换 Jinja 变量）→ 传到目标机 `"{{ lvs_realserver.helper }}"`；`chmod "0755"` |
| 6 | Install the loopback VIP systemd unit | `template` | 在控制机渲染 `winter-lvs-vip.service.j2`（替换 Jinja 变量）→ 传到目标机 `"/etc/systemd/system/{{ lvs_realserver.unit }}"`；`chmod "0644"` |
| 7 | Apply unit changes immediately | `meta` | 无 shell 等价；触发 handler 立即执行（`flush_handlers`） |
| 8 | Enable and start the loopback VIP service | `systemd` | `systemctl enable --now "{{ lvs_realserver.unit }}"` |
| 9 | Verify the VIP is present on loopback | `shell` | `set -o pipefail`<br>`ip addr show dev lo | grep -q "{{ lvs_realserver.vip }}/32"` |
| 10 | Print real server summary | `debug` | 无 shell 等价；仅打印信息到部署输出 |

---

## 6. 生命周期 / 操作

### 6.1 uninstall

- **部署什么**：无（卸载：停服、删 unit/配置/二进制、关防火墙；数据默认保留，清理需显式 opt-in）。
- **怎么部署**：共 11 个 task，按表中顺序执行。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Validate destroy options | `assert` | 无 shell 等价；这是配置/状态断言，失败即中止（阅读 `that:` 与 `fail_msg`） |
| 2 | Discover installed platform units | `stat` | `stat "/etc/systemd/system/{{ item }}.service"` |
| 3 | Stop and disable platform services | `systemd` | `systemctl enable --now "{{ item.item }}"` |
| 4 | Remove systemd units | `file` | `rm -f "{{ item }}"` |
| 5 | Reload systemd | `systemd` | `systemctl enable --now <service>` |
| 6 | Remove platform configuration and binaries | `file` | `rm -f "{{ item }}"` |
| 7 | Reload Nginx after removing site fragments | `systemd` | `systemctl enable --now nginx` |
| 8 | Remove internal repo firewall rule | `shell` | `set -euo pipefail`<br>`rule='rule family=ipv4 source address={{ uninstall.firewall.cidr }} port port={{ uninstall.firewall.port }} protocol=tcp accept'`<br>`if firewall-cmd --permanent --query-rich-rule="$rule" >/dev/null 2>&1; then`<br>`firewall-cmd --permanent --remove-rich-rule="$rule" >/dev/null`<br>`firewall-cmd --reload >/dev/null`<br>`echo removed`<br>`else`<br>`echo unchanged`<br>`fi` |
| 9 | Remove service accounts (opt-in) | `user` | `useradd -r -s /sbin/nologin "{{ item }}"` |
| 10 | Purge explicitly listed data directories (opt-in) | `file` | `rm -f "{{ item }}"` |
| 11 | Report destroy result | `debug` | 无 shell 等价；仅打印信息到部署输出 |

### 6.2 reconfigure

- **部署什么**：无新组件——重新收敛已有配置（端口、保留期等变更后重新渲染）。
- **怎么部署**：`deploy.yml` 是空壳（只有注释）；真正在 `validate.yml` 做配置校验（审计保留期 ≥ 180d、端口唯一性），收敛由 `site.yml` 的 play 通过 `include_role` 调用其他 role 的 deploy 完成。手动等价：先跑 `./deploy.sh prechecks -t reconfigure` 看校验结果，再按变更后涉及的 role 重跑 deploy。

### 6.3 upgrade

- **部署什么**：把各组件收敛到 pinned 版本，并写出升级前 manifest 供回滚。
- **怎么部署**：`deploy.yml` 是空壳；`validate.yml` 校验目标版本与控制机制品校验和、记录升级前 manifest；`verify.yml` 做升级后验收。收敛由 `site.yml` 编排。手动等价：`./deploy.sh prechecks -t upgrade` 校验 → 按 `prod.version` 更新各 role 的制品 → 重跑各 role deploy → `./deploy.sh verify`。

### 6.4 verify

- **部署什么**：无——只读验收 role，唯一"写入"是 deployment manifest。
- **怎么部署**：不部署；由 `site.yml` 以 `tasks_from: acceptance` 直接加载 `acceptance.yml`（7 个 task）。

| # | task | 模块 | 手动等价命令 |
|---|---|---|---|
| 1 | Verify internal artifact repo is reachable | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "{{ repo_nginx.base_url }}/SHA256SUMS.txt"` |
| 2 | Verify Server health endpoint | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ ansible_host }}:{{ winter_server.port }}/healthz"` |
| 3 | Verify Nginx site with the platform Host header | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "https://127.0.0.1:{{ site.https_port }}/healthz"` |
| 4 | Verify API reverse proxy | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "https://127.0.0.1:{{ site.https_port }}/api/v1/healthz"` |
| 5 | Verify local monitoring health endpoints | `uri` | `curl -fsS -o /dev/null -w "%{http_code}" "http://{{ victoriametrics_listen_addr }}:{{ item.value.port }}{{ item.value.health_path }}"` |
| 6 | Record deployment manifest | `copy` | `cp <控制机 manifest> <目标路径>`（写出 deployment manifest） |
| 7 | Print acceptance summary | `debug` | 无 shell 等价；仅打印验收摘要 |

---

## 7. 手动执行的注意事项

1. **顺序**：role 之间有依赖（repo-nginx 必须最先），手动执行时按上面分组顺序。
2. **变量**：表格里的 `{{ ... }}` 需从 `group_vars/all.yml` 或 inventory 取值；手动执行时先确认实际值。
3. **幂等**：Ansible task 多数带 `when`/`changed_when` 保证幂等；手动命令需要自己判断"是否已满足"。
4. **handler**：`meta: flush_handlers` 触发的重启，手动时需在配置变更后显式 `systemctl restart`。
5. **制品**：离线站点的 RPM/tarball/wheel 从内部 repo（`repo_nginx.base_url`）拉取，不要联网下载。
6. **安全**：含密钥的 `server.env` 手动渲染时保持 0640，不要落到 shell history 或日志。

> 完整部署顺序与可直接复制的命令见 [manual.md](./manual.md)。

---

## 8. 每个 role 部署完怎么确认成功（就地验证）

不用等最终 `verify`——每个 role 部署完就地跑下面命令，确认它真的好了再往下走。
命令中的变量取值来自 `group_vars/all.yml` / inventory；`{{ ... }}` 需替换成实际值。

| role | 就地验证命令 | 期望结果 |
|---|---|---|
| system-checks | `./deploy.sh prechecks -t system-checks` | failed=0；任何失败即停（ADR-64） |
| os-init | `chronyc tracking \| grep 'Leap status'` | `Normal`；`systemctl is-active chronyd` = active |
| podman | `podman --version` | 打印版本号，rc=0 |
| bootstrap | `sysctl br_netfilter\.enable\|cat /proc/mounts \| grep <data_disk>` | 参数=1；数据盘已挂载到目标点 |
| repo-nginx | `curl -fsS -o /dev/null -w '%{http_code}' http://<repo-host>:8082/SHA256SUMS.txt` | 200 |
| etcd | `etcdctl endpoint health --cluster` | 所有成员 `healthy` |
| postgresql | `psql -h 127.0.0.1 -p 5432 -U winter -d winter -c 'select 1'` | 返回 1 行（单实例场景） |
| patroni | `patronictl -c /etc/patroni.yml list` | 1 Leader + N Replica，State=running |
| haproxy | `systemctl is-active haproxy` + `curl -s http://127.0.0.1:5434/` | active；返回非 503 |
| nginx | `nginx -t` + `curl -k https://127.0.0.1:{{ site.https_port }}/healthz` | syntax ok / 200 |
| victoriametrics | `curl -fsS http://127.0.0.1:8428/health` | 200（`/-/healthy` 视组件） |
| vmalert | `curl -fsS http://127.0.0.1:8880/health` | 200 |
| victorialogs | `curl -fsS http://127.0.0.1:9428/health` | 200 |
| alertmanager | `curl -fsS http://127.0.0.1:9093/-/healthy` | 200 |
| grafana | `curl -fsS http://127.0.0.1:3000/api/health` | `{"database":"ok",...}` |
| winter-server | `curl -sk https://127.0.0.1:{{ site.https_port }}/api/v1/healthz` | `ok`（Nginx 反代后）；直连 `http://<addr>:{{ winter_server.port }}/healthz` 亦可 |
| harbor | `curl -fsS http://<harbor-host>:<http_port>/api/v2.0/health` | 200（需先 `enabled: true`） |
| named | `dig @127.0.0.1 <test-name> +short` | 返回预期 A 记录 |
| winter-agent | `systemctl is-active winter-agent` + 查 Server 端 enrollment | active；Agent 已注册 |
| keepalived | `systemctl is-active keepalived` + `ip addr show <interface> \| grep <vip>` | active；VIP 在网卡上（Director） |
| lvs-director | `ipvsadm -Ln` | 有 RealServer 条目 |
| lvs-realserver | `ip addr show lo \| grep <vip>` | VIP 在 loopback 上，ARP 抑制生效 |
| verify | `./deploy.sh verify` | 7 项全过，写出 deployment manifest |

> 端口/路径以各 role defaults 为准（见姊妹篇 §0.5 配置速查）；上面是出厂默认值。

---

## 9. 失败后怎么办（幂等性 / 半成品 / 回滚）

### 9.1 通用原则

1. **重跑是安全的**：绝大多数 task 幂等（`create ... if not exists` / `on conflict do nothing` /
   同目录 `mv` 比对 / `when: 未满足才执行`）。失败后修好根因，**直接重跑同一条 deploy 命令**，
   不需要回滚到干净状态。
2. **失败即停**：`site.yml` 的 play 设了 `any_errors_fatal: true`，某主机失败会中止整个 play。
   修好后重跑该 tag 即可，已成功的 task 会被跳过（changed=0）。
3. **看失败任务的 fail_msg**：ADR-64 要求 fail_msg 写清"期望值 / 实际值 / 怎么修"——
   按提示改 `group_vars/all.yml` 后重跑，不要直接改 defaults。

### 9.2 分 role 半成品风险与恢复

| 场景 | 可能的半成品状态 | 恢复方式 |
|---|---|---|
| repo-nginx 发布中途失败 | 制品已同步到发布目录但站点未重载 | 重跑 `deploy -t repo-nginx`；`curl SHA256SUMS.txt` 确认 |
| postgresql 安装中途失败 | RPM 已装但库/账号未建 | 重跑 `deploy -t postgresql`；task 检测已有实例会跳过安装 |
| patroni 引导中途失败 | PG 已起但集群未形成 | 重跑 `deploy -t patroni`；`patronictl list` 确认；必要时清理 data_dir（**会丢数据**，须显式） |
| haproxy 配置校验失败 | 配置已渲染但 `haproxy -c` 未过、服务未重启 | 修配置后重跑；旧 unit 仍在跑，不会中断现有连接 |
| nginx 证书/站点失败 | 自签证书已生成但 winter.conf 未生效 | 重跑 `deploy -t nginx`；证书仅首次生成（已存在会跳过） |
| winter-server 二进制换了但服务没起 | 新二进制已 `mv` 到 `/usr/local/bin`，但 handler 未触发重启 | 重跑 `deploy -t winter-server`，或手动 `systemctl restart winter-server` + 探 `/healthz` |
| winter-server 配置渲染失败 | env/config.toml 之一写了、另一个没写 | 重跑；两个模板独立幂等；注意 0640 权限 |
| 监控组件 tarball 已解压但 unit 没起 | 二进制落盘、marker 已更新 | 重跑对应 role；marker 匹配不会再重装二进制，只补 unit |
| etcd 集群引导失败 | 部分节点已起但未 quorum | 全节点重跑 `deploy -t etcd`；`etcdctl endpoint health` 确认 |
| keepalived/LVS 失败 | VIP 加在部分节点、路由未同步 | 重跑对应 role；先 `systemctl is-active keepalived`，再查 VIP 位置 |

### 9.3 回滚

- **配置回滚**：改回 `group_vars/all.yml` 的值 → 重跑对应 role（配置类 task 会重新渲染）。
  代码若已 `git revert`，需同步把服务器上的配置收敛回去——Ansible 不会自动感知 git 历史。
- **版本回滚**：`upgrade` 在升级前写出 manifest（`upgrade/validate.yml` 的 `Save pre-upgrade manifest`），
  按 manifest 里的版本把制品换回旧版 → 各 role 重跑 → `verify`。
- **数据保护**：`postgresql.purge_data`、`uninstall.purge_data` 默认 `false`——
  卸载/重建默认保留数据目录，删除须显式 `-e` opt-in。
- **禁止**：不要直接 `rm -rf` 数据目录或手改 systemd unit 来"恢复"——
  配置由 role 渲染，手改会在下次部署被覆盖，且失去可追溯性。

> 完整回滚/重来流程见 [manual.md](./manual.md) §11。