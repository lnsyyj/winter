# Role 参考手册：每个 role 检查什么 / 怎么检查 / 部署什么 / 怎么部署

> **用途**：部署前评估、变更 review、验收对照的速查表。
> **真相源**：`deploy/roles/<role>/tasks/*.yml` 与 `deploy/roles/<role>/defaults/main.yml`；本文是人工整理的视图，代码变更时须同步更新本文。
> **命令入口**：`./deploy.sh <action> -t <tag>`，完整示例见 `./deploy.sh --help`。
> **姊妹篇**：部署视角（部署什么 / 怎么部署 / 每个 task 的手动命令）见 [roles-deploy-reference.md](./roles-deploy-reference.md)。
> **⚠️ 看错文件是常见坑**：预检的真相源是 `roles/<role>/tasks/precheck.yml`；
> 不少 role 还有个 `prechecks.yml`，多为薄转发或历史副本。**review 预检只看 `precheck.yml`**（详见 §0.2）。

---

## 0. 通用机制（先读这一节）

### 0.1 action 与 tag 正交

- 第一个参数 **action** 决定 `winter_ops_action`，即**做什么**：`deploy`（收敛）、`prechecks`（只读检查）、`destroy`、`verify`、`reconfigure`、`upgrade`。
- `-t` 是 Ansible `--tags`，决定**对哪个软件/操作做**：组件 tag、操作 tag（如 `postgresql-ha`）、生命周期 tag、以及 `system-checks.*` 子 tag。
- 两者组合：`./deploy.sh prechecks -t etcd` = 对 etcd 跑只读检查（不部署）。

### 0.2 role 内 task 分发（ADR-42 / ADR-59）

每个 `roles/<role>/tasks/main.yml` 实质是一行分发器：

```yaml
- ansible.builtin.include_tasks: "{{ winter_ops_action | default('precheck') }}.yml"
```

- action=`prechecks` → 内部变量映射为 `precheck` → 加载 `tasks/precheck.yml`
- action=`deploy` → 加载 `tasks/deploy.yml`
- 部分 role 还有 `ha.yml` / `scale-out.yml` / `validate.yml`，由**操作 tag**在 `site.yml` 直接指向，不走 action 分发。

**⚠️ 默认值是只读的（ADR-65，fail-safe）**：`main.yml` 写的是
`winter_ops_action | default('precheck')`——**未显式指定 action 时退到只读检查，绝不默认部署**。
23 个 role 默认 `precheck.yml`；`reconfigure`/`upgrade` 默认 `validate.yml`，`verify` 默认 `acceptance.yml`
（这三个没有 `precheck.yml`，指向各自的只读文件）。正常路径由 `deploy.sh` 用 `-e winter_ops_action=<action>`
显式注入，所以 `./deploy.sh deploy -t <tag>` 仍会部署——默认值只保护"绕过 deploy.sh 直接跑 ansible"的场景。

**关于 `prechecks.yml`**：部分 role 同时存在 `precheck.yml` 与 `prechecks.yml`，后者多为薄转发（`include_tasks: precheck.yml`）或历史副本。**实际执行的是 `precheck.yml`**（action 映射目标），本文所有"检查项"均以 `precheck.yml` 为准。

### 0.3 三种动作的定义

| 动作 | 含义 | 只读 | 典型命令 |
|---|---|---|---|
| **检查** prechecks | 部署前置校验：不装包、不写文件、不改服务 | 是（全部 `changed_when: false`） | `./deploy.sh prechecks -t postgresql` |
| **部署** deploy | 收敛到目标状态：装包、渲染配置、启服务、等健康 | 否（幂等） | `./deploy.sh deploy -t postgresql` |
| **操作** operation | 事务动作：HA 切换、扩缩容、迁移、卸载、升级 | 否（有副作用） | `./deploy.sh deploy -t postgresql-scale-out -e '...'` |

**系统级预检** `system-checks` 是全局预检（OS/资源/时钟/内核/网络/端口/制品），作用于所有主机，不分软件。

### 0.4 检查手法与部署手法（全 role 通用）

**检查手法**只有几类，全部只读：

| 手法 | 模块 | 用途 |
|---|---|---|
| 断言 | `ansible.builtin.assert` | 校验配置值、状态、取值范围；带 `fail_msg`（期望/实际/怎么修） |
| 探测 | `stat` / `command` / `shell` | 探测文件、目录、端口占用、二进制版本、内核模块 |
| HTTP 探活 | `uri` | 探测健康端点（部署后检查常用） |
| 查找 | `find` / `slurp` | 在控制机找离线 RPM / tarball / 清单 |
| 报告 | `debug` | 输出探测结果，不判定失败 |

`command`/`shell` 探测一律 `changed_when: false`，多数还配 `failed_when: false` + 后续 `assert`，目的是**把"探测失败"转成可读的 `fail_msg`**，而不是让 Ansible 抛出原始错误。

**部署手法**标准套路（非每个 role 全有）：断言前置 → 收集现状只装缺失 → 从内部 repo 拉制品并校验 → 建账号/目录/权限 → 渲染配置与 unit → `flush_handlers` → 启服务 → 防火墙/SELinux → 健康等待 → 报告。

### 0.5 配置项从哪里来、怎么改（review 必查）

**真相源**：每个 role 的 `roles/<role>/defaults/main.yml`（ADR-63 恢复 role 自带 defaults）。
`deploy/scripts/build-role-defaults.py` 把各 role defaults 聚合进 `group_vars/all.yml` 的标记块，
解决单 tag 跨 role 的变量可见性——**改配置改 `group_vars/all.yml`，不要直接改 defaults**。

**三级覆盖**（与优先级从低到高）：

| 层级 | 位置 | 用法 | 持久性 |
|---|---|---|---|
| 程序默认 | `roles/<role>/defaults/main.yml` | 不要改（会被聚合脚本覆盖） | 版本化 |
| 站点配置 | `group_vars/all.yml` 的 `<name>.*` 块 / `<name>_overrides` | 日常调参入口 | 版本化但含密钥、文件 gitignored |
| 运行时覆盖 | `./deploy.sh deploy -t <tag> -e '<name>.key=value'` | 临时试验、演练 | 一次性，不落盘 |

**各 role 配置项速查**（只列关键项，完整列表看对应 defaults）：

| role | 键数 | 关键项（默认值） |
|---|---:|---|
| system-checks | — | 阈值在 `prechecks.*`（`supported_os` / `min_cpu` / `min_mem_gb` / `min_root_gb` / `artifact_targets`） |
| os-init | 3 | `enabled=true`, `packages`（17 个系统工具包，含 net-tools）, `chrony.*`（servers / include_dir / service） |
| podman | 3 | `enabled=true`, `package=podman`, `disablerepo=[]` |
| bootstrap | 5 | `enabled=true`, `enforce_kernel=true`, `sysctl_file`, `data_disk.*` |
| repo-nginx | 5 | `listen_port=8082`, `src=<控制机>/artifacts/repo`, `root=/var/lib/winter/www/repo`, `allow_cidr` |
| etcd | 7 | `client_port=2379`, `peer_port=2380`, `data_dir=/var/lib/etcd`, `tarball=etcd-v3.5.17-*` |
| postgresql | 35 | `port=5432`, `db_name=winter`, `purge_data=false`, `vip_iface_cidr`, HA 操作参数 |
| patroni | 11 | `port=5433`, `rest_port=8008`, `data_dir=/var/lib/pgsql/17/ha`, `pg_major=17` |
| haproxy | 7 | `listen_port=5434`, `rpm=haproxy-2.8.14-*`, `check_interval/fall/rise` |
| nginx | 8 | `http_port=80`, `https_port=443`, `server_name=winter.local`, `api_upstream=http://127.0.0.1:8081`, `tls_days=825` |
| victoriametrics | 21 | `ports` / `listen_addr` / `bind_addr`, `health_retries=30`, `nodes` |
| vmalert / victorialogs / alertmanager / grafana | 各 6~7 | `enabled=true`, `tarball=<版本>`, `port` 取自 `victoriametrics_ports.*`, `health_path` |
| winter-server | 39 | `port=8081`, `listen_addr=127.0.0.1`, `env_file/server.env`, `config_file/config.toml`, `retention.*`, `task_*` |
| harbor | 18 | `enabled=false`（默认关）, `mode=builtin`, `version=v2.11.0`, `http_port=80` |
| named | 26 | `enabled=false`, `listen_port=53`, `install_method=package`, `zone.*` |
| winter-agent | 16 | `enabled=true`, `node_id=inventory_hostname`, `server_address=winter.local:443` |
| keepalived | 16 | `enabled=false`, `vip=""`, `vips=[]`, `interface=eth0`, VRRP 口令 |
| lvs-director / lvs-realserver | — / 4 | Director 复用 keepalived 配置；RealServer `vip` 继承 `keepalived.vip` |
| verify / reconfigure / upgrade / uninstall | 0 / — / 2 / 9 | `upgrade.target_version`, `uninstall.purge_data=false`（数据默认保留） |

> ⚠️ **改完 role defaults 必须重新聚合**：`group_vars/all.yml` 含 ADR-63 生成的
> `os_init_defaults` 等标记块，其优先级高于 role 的 `defaults/main.yml`——只改后者
> 不会生效。正确顺序：改 `roles/<role>/defaults/main.yml` → 在 `deploy/` 下跑
> `python3 scripts/build-role-defaults.py` → 用 `deploy.sh` 重收敛。
> 历史踩坑：2026-12-26 补系统工具包时只改 defaults 未聚合，导致 `dnf` 任务被跳过。

> ⚠️ **含密钥的配置项**（DB 口令、JWT_SECRET、VRRP 口令、Grafana 口令）只在 `group_vars/all.yml` 的 `vault_*` 或软件字典里，本表不列值；`all.yml` 是 gitignored，禁止入库。

---

### 0.6 变更操作逐 role 确认（ADR-66）

`group_vars/all.yml` 的全局开关 `winter_ops_confirm_each_role`（默认 `false`）：
- **只对非 prechecks 生效**：`deploy` / `destroy` / `verify` / `reconfigure` / `upgrade` 及全部操作切片；
  `prechecks` 只读，永不暂停。
- 开启后，每个 role 执行前用 `ansible.builtin.pause` 弹提示（含角色名与动作），
  按 Enter 继续；**中止须 `Ctrl+C` 然后 `a`**（输入 `no` 不会中止）。
- 入口两处：26 个 `main.yml` 的分发器前 + `site.yml` 的 19 个 `include_role` 操作 play 前。
- **⚠️ 需要交互 TTY**：CI/cron/后台任务必须保持关闭，否则会挂住。
- 紧急关闭：改开关为 `false` 重跑，或 `./deploy.sh ... -e winter_ops_confirm_each_role=false`。

## 1. 系统层 role（4 个）

### 1.1 system-checks — 全局预检（tag: `system-checks`）

**检查什么 / 怎么检查**：7 个子类通过 `import_tasks` 加载，可用子 tag 单独跑（如 `-t system-checks.os`）。ADR-64：全部严格，失败即停。

| 子类（子 tag） | 检查项 | 检查方法 |
|---|---|---|
| `os` | OS 基线（CentOS Stream 9 / 允许的 pretty-name） | `slurp` 读 `/etc/os-release` → `assert` 匹配已解析基线 |
| `resources` | CPU/内存下限、根分区空间、数据盘数量 | `command`（`df`/`nproc`/`free`/`lsblk`）→ `assert` 阈值 |
| `time` | chrony 同步状态与时钟偏移 | `command chronyc tracking` → 计算 offset → `assert` 上限 |
| `kernel` | 必需内核参数 | `sysctl` 读取 → `assert` 逐项匹配期望值 |
| `network` | 默认路由、必需主机名、DNS 解析；SELinux 状态仅报告 | `ip route` / `getent` → `assert`；SELinux `debug` 不判定 |
| `ports` | 接入层端口未被非本平台进程占用 | `ss -H -lntup` → `assert` 过滤本平台进程后为空 |
| `artifacts` | 制品 URL 可达性（**强制**：`prechecks.artifact_targets` 必配） | `assert` 配置存在 → `uri` 逐个探测 → `assert` 全部可达 |

- **部署什么**：无——这是只读 role，deploy 动作仅打印说明。

### 1.2 os-init — 系统初始化（tag: `os-init`）

| 检查项 | 检查方法 |
|---|---|
| RedHat 家族发行版 | `assert` `ansible_facts.os_family == "RedHat"` |
| 包列表 / chrony 配置合法、NTP 项无空白 | `assert` 逐项校验 |
| chrony 配置父目录存在 | `stat` 探测 + `assert` |
| `chronyd` unit 可用 | `command systemctl cat <service>` + `debug` 报告（不判定失败） |

- **部署什么**：基础包（python3/pip/curl/wget/chrony，只装缺失）、`/etc/chrony.d/winter.conf`、`/etc/chrony.conf` 的 include、启动 chronyd。podman 不在本 role（独立 role）。
- **怎么部署**：`rpm -qa` 收集已装 → `dnf` 只装差集 → `lineinfile` 加 include → `systemd` 启服务 → `chronyc` 报告。

### 1.3 podman — 容器运行时（tag: `podman`）

| 检查项 | 检查方法 |
|---|---|
| podman 二进制存在且可运行 | `command podman --version`（`failed_when: false`）→ `assert rc == 0` |
| 版本可见 | `debug` 打印 `stdout`（仅成功时） |

> 说明：`precheck.yml` 为上述 3 个任务；`prechecks.yml` 是薄转发。容器运行时固定为 podman（ADR-11），不使用 docker。

- **部署什么**：podman 包（从 OS repo，只装缺失）。
- **怎么部署**：收集已装 RPM → `dnf` 装差集 → 验证二进制。

### 1.4 bootstrap — 引导（tag: `bootstrap`）

- **检查什么**：无独立 precheck，依赖 `system-checks` 全局预检。
- **部署什么**：winter sysctl profile、加载 `br_netfilter`、数据盘文件系统（**显式开启且盘为空才格式化**）、挂载点、`/etc/fstab`、挂载数据盘。
- **怎么部署**：`lineinfile` 写 sysctl → `modprobe` → `stat`/`blkid` 判断盘状态 → `mkfs.xfs`（受控）→ `fstab` + `mount`。

---

## 2. 基础设施 role（6 个）

### 2.1 repo-nginx — 内部制品源（tag: `repo-nginx`）

| 检查项 | 检查方法 |
|---|---|
| 配置合法（base_url / 端口 / 目录） | `assert` |
| 控制机制品源目录存在且为目录 | `stat`（`delegate_to` 控制机）+ `assert` |
| `SHA256SUMS` 清单存在 | `stat` + `assert` |
| 8082 端口空闲或已被 nginx 占用 | `shell ss -H -lntup` + `assert`（reject 非 nginx 监听） |

- **部署什么**：nginx、SELinux 端口标签、`/var/lib/winter/www/repo` 发布目录、同步 rpm/tarball/pip、repo 站点配置、防火墙。
- **怎么部署**：`dnf` 装 nginx → `synchronize`/`copy` 制品 → 渲染站点 → `nginx -t` → 重载 → `curl` 自检。
- **⚠️ 部署顺序**：必须最先部署，其他组件从这里拉制品；更新制品后须重跑本 role 才会发布到下载目录（见部署实战踩坑 13）。

### 2.2 etcd — 分布式键值（tag: `etcd`）

- **检查什么**：无独立 precheck（端口由 `system-checks` 全局检查）。
- **部署什么**：etcd/etcdctl 静态二进制（内部 repo）、数据目录、systemd unit、集群子网防火墙、等集群健康。
- **怎么部署**：`get_url` 拉取 → `unarchive`/`copy` → 渲染 unit → `systemd` → `etcdctl endpoint health` 等 quorum。

### 2.3 postgresql — 系统 PG（tag: `postgresql`；操作 tag: `postgresql-ha` / `scale-out` / `scale-in` / `migrate`）

| 检查项 | 检查方法 |
|---|---|
| 发行版受支持 | `assert` os_family / distribution |
| 配置与口令合法（长度、必填） | `assert` |
| 内部 repo base_url 已配置 | `assert` |
| 控制机离线 RPM 存在 | `find`（控制机）+ `assert` 至少一个 |
| 5432 端口空闲或已属 postgres | `shell ss` + `assert` |

- **部署什么**：系统 PG 17（仅未检测到实例时安装）、数据目录、`winter` 库与应用账号、可选 tune。
- **怎么部署**：`rpm -qa` 检测 → 无实例才 `dnf install` → `systemd` → 等连接 → `postgresql` 模块建 role/db → 报告。
- **操作方式**：`ha.yml` / `scale-out.yml` / `scale-in.yml` / `migrate.yml` 由操作 tag 触发，通过 `include_role` 编排 etcd/Patroni/HAProxy。迁移是 stop-the-world。

### 2.4 patroni — PG 高可用（tag: `patroni`）

- **检查什么**：无独立 precheck（`precheck.yml` 为空；依赖 PG 与 etcd 的 precheck）。
- **部署什么**：pip3、Patroni（离线 wheel，不访问 PyPI）、`patroni.yml`、`post_bootstrap` 脚本、systemd unit、PG/REST 端口防火墙。
- **怎么部署**：`dnf` 装 pip → `pip install --no-index` → 渲染配置 → `systemd` → 等 REST API → `patronictl` 查状态。

### 2.5 haproxy — 数据库/API 入口（tag: `haproxy`）

- **检查什么**：无独立 precheck。
- **部署什么**：HAProxy RPM（本地安装，不访问远端 repo）、配置、SELinux 标签、入口端口防火墙。
- **怎么部署**：`dnf localinstall` → 渲染配置 → `haproxy -c` 校验 → `systemd` → 查询当前 primary。

### 2.6 nginx — Web 接入层（tag: `nginx`；参与 `application-ha`）

| 检查项 | 检查方法 |
|---|---|
| 发行版受支持 | `assert` os_family == RedHat |
| 配置合法（server_name / 端口 / api_upstream / doc_root / tls_days） | `assert` |
| 80/443 端口空闲或已属 nginx | `shell ss` + `assert`（reject 非 nginx 监听） |
| 站点数据父目录存在 | `stat` + `assert` |

- **部署什么**：nginx、SELinux 反向代理放行、防火墙、站点目录、自签证书（仅首次）、占位首页、`winter.conf`、健康检查端点。
- **怎么部署**：`dnf` 装 nginx → `openssl` 自签 → 渲染站点 → `nginx -t` → `flush_handlers` → 探健康端点。

---

## 3. 监控栈 role（5 个，ADR-59/60 各自独立）

### 3.1 victoriametrics — 监控主栈（tag: `victoriametrics`）

| 检查项 | 检查方法 |
|---|---|
| 栈已启用 | `assert` |
| Grafana 管理员口令已设置 | `assert` |
| 控制机 5 组件 tarball 齐全 | `stat` + `assert` |
| 组件端口空闲或已属本栈 | `shell ss` + `assert` |
| 配置父目录存在、可创建 | `stat` + `assert` |

- **部署什么**：5 组件二进制、服务账号、数据/配置/规则目录、Alertmanager 配置、vmalert rules、Grafana 配置/数据源、systemd unit。
- **怎么部署**：从内部 repo 拉 tarball → 校验 → 解压 → 按 marker 只装变化二进制 → 渲染配置/规则/unit → `systemd` → 等健康。
- **操作 tag**：`victoriametrics-scale-out` / `victoriametrics-scale-in`（编排 VM 副本注册/摘除）。

### 3.2~3.5 vmalert / victorialogs / alertmanager / grafana — 独立组件

这四个 role 的 `precheck.yml` 是**部署后健康探测**（不是部署前校验），统一 2 个任务：

| 检查项 | 检查方法 |
|---|---|
| 健康端点返回 200 | `uri` `url="http://<listen_addr>:<port><health_path>"` `status_code: 200`（`changed_when/failed_when: false`） |
| 汇总判定 | `assert status == 200`，带健康/失败消息 |

- **部署什么**：各自二进制（Grafana 为整目录，含前端静态资源）、配置/规则、systemd unit。
- **怎么部署**：从内部 repo 拉 tarball → 校验 → marker 判断变化 → 落盘 → 渲染配置/unit → `systemd` → 等健康。
- **各自健康端点**：vmalert `/-/healthy`、victorialogs `/health`、alertmanager `/-/ready` 或 `/api/v2/status`、grafana `/api/health`（实际路径以各 role defaults 的 `health_path` 为准）。

---

## 4. 应用与网络 role（4 个）

### 4.1 winter-server — 管理面（tag: `winter-server`）

| 检查项 | 检查方法 |
|---|---|
| Server 已启用 | `assert` |
| 配置合法（listen_addr / 必填项） | `assert` |
| JWT/管理员口令存在且长度足够 | `assert`（JWT_SECRET ≥ 32） |
| 副本数与 DB 地址匹配（多副本须指向 HAProxy 入口） | `assert` |
| 控制机二进制存在 | `stat` |
| 内部 repo 二进制可用 | `assert` repo URL + 探测 |
| 8081 端口空闲或已属 winter-server | `shell ss` + `assert` |

- **部署什么**：Go 二进制、`/etc/winter/server.env`（密钥，0640）、`/etc/winter/config.toml`（非敏感运维参数，0640）、systemd unit（带 `WINTER_CONFIG`）、防火墙、SELinux 标签。
- **怎么部署**：`get_url` 拉二进制 → 同目录 `mv` 避免 ETXTBSY → 渲染 env 与 config.toml → `flush_handlers` → `systemd` → 探 `/healthz`。
- **配置优先级**：环境变量（`server.env`）> `config.toml` > 程序默认值（见 AGENTS.md §4.6 / server/README.md）。

### 4.2 harbor — 镜像仓库（tag: `harbor`；参与 `application-ha`）

| 检查项 | 检查方法 |
|---|---|
| Harbor 已启用、mode 合法（builtin/external） | `assert` |
| hostname / 端口 / 凭据齐全 | `assert` |
| external 模式的 PG/Redis/NFS 依赖已配置 | `assert` |
| 控制机离线安装包存在 | `stat`（控制机）+ `assert` |
| Docker 与 docker-compose 可用 | `command docker --version` / `<compose> --version` + `assert` |
| 容器运行时前置满足 | `assert` |
| Harbor HTTP 端口空闲或已属 Harbor/Docker | `shell ss` + `assert` |

- **部署什么**：目录、数据卷（builtin）或 NFS 挂载（external）、`harbor.yml`、加载镜像、`docker-compose up -d`。
- **怎么部署**：`get_url` 拉离线包 → 解压 → 渲染 `harbor.yml` → `docker load` → `docker-compose up` → 等健康端点。

### 4.3 named — DNS（tag: `named`）

| 检查项 | 检查方法 |
|---|---|
| 推导 VIP 地址 | `set_fact` |
| 基础配置 / 拓扑 / 主从角色合法 | `assert` |
| 包源可用（repo 或离线 RPM） | `assert` |
| 控制机离线 RPM 存在 | `find`（控制机）+ `assert` |
| 53 端口空闲或可被释放（systemd-resolved） | `shell ss` + `assert` |
| 防火墙工具可用 | `command firewall-cmd --state` + `assert` |

- **部署什么**：BIND 9、主从 zone、`named.conf`、A 记录（含 VIP）、让 systemd-resolved 让出 53、防火墙。
- **怎么部署**：`dnf` 或本地 RPM 装 → 释放 systemd-resolved stub → 渲染 zone → `named-checkconf` → `systemd` → `dig` 本地解析验证。

### 4.4 winter-agent — 执行代理（tag: `winter-agent`）

- **检查什么**：无独立 precheck（`precheck.yml` 为空）；部署时验 CA 与制品存在。
- **部署什么**：服务账号、目录、CA/私钥/证书（或本地生成 CSR）、二进制、env、unit、sudo 白名单。
- **怎么部署**：`get_url` 拉二进制 → 本地生成密钥/CSR → 渲染配置 → `systemd` → 验证 active + 报告 enrollment 状态。

---

## 5. HA / LVS role（3 个）

### 5.1 keepalived — VIP 漂移（tag: `keepalived`）

| 检查项 | 检查方法 |
|---|---|
| HA 已启用、至少一个 VIP、VRRP 口令合法 | `assert` |
| VIP 网卡存在 | `command ip link show <interface>` + `assert` |
| Director 与 RealServer 角色不重叠 | `assert` |
| LVS 前置满足 | `assert` |
| VIP 与 RealServer L2 可达 | `assert`（基于 `ping` 结果） |
| `ip_vs` 模块可用且可加载 | `command modinfo ip_vs` + `assert` |

- **部署什么**：keepalived、`ip_vs` 模块、健康检查脚本（Nginx/LVS）、`keepalived.conf`、unit。
- **怎么部署**：`dnf` 装 → 渲染配置 → `systemd` → 打印摘要。

### 5.2 lvs-director（tag: `lvs-director`）

- **检查什么**：断言本机是 LVS Director（1 个 `assert`）。
- **部署什么**：发现 RealServer/VRRP peer、强制 LVS 模式、keepalived + LVS 配置、健康检查脚本。
- **怎么部署**：复用 keepalived role 的部署步骤，注入发现的后端列表。

### 5.3 lvs-realserver（tag: `lvs-realserver`）

- **检查什么**：断言本机是 LVS RealServer（1 个 `assert`）。
- **部署什么**：ARP 抑制 sysctl、loopback VIP helper 脚本 + unit、启动 VIP 服务。
- **怎么部署**：`sysctl` → `systemd` → 验证 VIP 在 `lo` 上。

---

## 6. 生命周期 / 操作 role（4 个）

| role | 检查什么 / 怎么检查 | 做什么 / 怎么做 |
|---|---|---|
| **verify** | 7 项验收（`acceptance.yml`，由 `site.yml` 以 `tasks_from: acceptance` 直接加载）：制品仓可达、Server `/healthz`、Nginx 站点（带平台 Host 头）、API 反代、本地监控健康端点、记录 deployment manifest、打印验收摘要；手法为 `uri` + `assert` + `copy` | 不部署，只读验收并写出 manifest |
| **reconfigure** | `validate.yml`：审计保留期下限（ADR-32 硬底线 180d）、端口唯一性（`assert`）→ `debug` 报告有效配置 | 校验后重新收敛；无独立 deploy task，靠 `include_role` 复用其他 role 的 deploy |
| **upgrade** | `validate.yml`：目标版本已提供、控制机离线制品校验和（`slurp`/`stat`）→ `copy` 升级前 manifest 供回滚 → `debug` 升级计划与回滚路径 | 校验制品 → 收敛到 pinned 版本 → 重跑验收 |
| **uninstall** | `precheck.yml` 为空；校验 destroy 选项（数据默认保留） | 发现平台 unit → 停服 → 删 unit/配置/二进制 → 关防火墙规则 → 可选删账号与数据目录（需显式 opt-in） |

---

## 7. 依赖关系与"什么时候跑什么"

### 7.1 role 依赖图

```mermaid
graph LR
    SC[system-checks 全局预检] --> OS[os-init]
    OS --> PD[podman]
    OS --> BP[bootstrap]
    RN[repo-nginx 制品源] --> PG[postgresql]
    RN --> ET[etcd]
    RN --> VM[victoriametrics 栈]
    RN --> SR[winter-server]
    RN --> HB[harbor]
    RN --> AG[winter-agent]
    ET --> PT[patroni]
    PG --> PT
    PT --> HA[haproxy]
    HA --> SR
    SR --> NG[nginx]
    NG --> KA[keepalived/LVS]
    NG --> VF[verify 验收]
```

**关键依赖**（review 时最容易漏）：

- `repo-nginx` 必须最先——所有 RPM/wheel/tarball 从它拉取；更新制品后必须重跑它才发布（踩坑 13）。
- `etcd` + `postgresql` → `patroni` → `haproxy`：PG HA 链路，顺序不可颠倒；迁移是 stop-the-world。
- `winter-server` 要在 `haproxy` 之后（多副本时 DB 指向 HAProxy 入口 5434），在 `nginx` 之前（api_upstream 指向 Server）。
- `keepalived` / LVS 在 `nginx` 之后（VIP 漂移的是接入层）。
- `verify` 最后（验收全链路）。

### 7.2 场景 → 该跑哪些 role

| 场景 | 跑什么 | 说明 |
|---|---|---|
| 首次全量部署 | 按 §7.3 顺序全跑 | 先 `prechecks -t system-checks` |
| 只改配置（如分页/超时/保留期） | `prechecks -t <role>` + `deploy -t <role>` | winter-server 改配置走 config.toml，由 role 重新渲染 |
| 加 PG 节点 | `-t postgresql-scale-out` | 节点须先在 `[etcd]` 组 |
| 加监控副本 | `-t victoriametrics-scale-out` | 编排 VM 副本注册 |
| 变更接入层 | `prechecks -t nginx,keepalived` → `deploy -t nginx,keepalived` | SELinux 关闭时 semanage 任务自动跳过 |
| 升级版本 | `prechecks -t upgrade` → 更新制品 → 各 role deploy → `verify` | 无独立 deploy task，靠编排 |
| 验收 | `./deploy.sh verify` | 只读，写出 deployment manifest |
| 卸载 | `-t uninstall`（带 `-e` 显式 opt-in 才删数据） | 数据默认保留 |

### 7.3 命令速查（按依赖顺序）

```bash
# 0. 全局预检（所有主机，任何时候都可先跑）
./deploy.sh prechecks -t system-checks

# 1. 系统层
./deploy.sh prechecks -t os-init,podman
./deploy.sh deploy   -t os-init,podman,bootstrap

# 2. 基础设施（repo-nginx 必须最先）
./deploy.sh deploy -t repo-nginx          # 制品源，其他组件从这里拉
./deploy.sh prechecks -t postgresql
./deploy.sh deploy   -t etcd,postgresql,patroni,haproxy,nginx

# 3. 监控
./deploy.sh prechecks -t victoriametrics  # 部署前：栈启用/tarball/端口
./deploy.sh deploy   -t victoriametrics,vmalert,victorialogs,alertmanager,grafana
./deploy.sh prechecks -t vmalert,victorialogs,alertmanager,grafana  # 部署后：健康端点

# 4. 应用与网络
./deploy.sh prechecks -t winter-server,harbor,named
./deploy.sh deploy   -t winter-server,harbor,named
./deploy.sh prechecks -t keepalived && ./deploy.sh deploy -t keepalived
./deploy.sh deploy   -t lvs-director,lvs-realserver
./deploy.sh deploy   -t winter-agent

# 5. 验收 / 生命周期
./deploy.sh verify
./deploy.sh prechecks -t reconfigure,upgrade   # 只跑 validate.yml
```

> 更多示例（含全部操作 tag 与 `-e` 参数）见 `./deploy.sh --help` 的 Examples。

---

## 8. review 检查清单

review 一个 role 的预检时，逐条确认：

1. **只读性**：所有 `command`/`shell` 是否都带 `changed_when: false`？（§4.4 硬性）
2. **fail_msg 可操作**：是否写清"期望值 / 实际值 / 怎么修"？只写"检查失败"视为未完成。
3. **不装包、不写文件、不改防火墙**：precheck 里不得有 `dnf`/`file`/`systemd`/`firewalld` 变更。
4. **探测失败转 assert**：`command`/`uri` 是否用 `failed_when: false` + 后续 `assert`，把原始错误转成可读消息？
5. **端口占用判定**：是否区分"本平台进程占用"（可接受，幂等重跑）与"外部进程占用"（真冲突）？
6. **控制机制品检查**：是否用 `delegate_to: localhost` 或 `find`/`stat`，而不是在目标机上找？
7. **本文同步**：role 的 precheck 新增/删除检查项时，本文对应表格是否同步更新？
