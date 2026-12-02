# Role 参考手册：检查什么 / 部署什么 / 怎么检查 / 怎么部署

> 面向运维与部署执行。每个 role 的真相源是 `roles/<role>/tasks/*.yml`；本文是速查视图。
> 命令入口统一为 `./deploy.sh <action> -t <tag>`，见 `./deploy.sh --help` 的 Examples。

## 0. 通用机制（先读这一节）

### 0.1 action 与 tag 正交

- 第一个参数（action）决定 `winter_ops_action`，即**做什么**：`deploy`（收敛）、`prechecks`（只读检查，映射为 `precheck`）、`destroy`、`verify`、`reconfigure`、`upgrade`。
- `-t` 是 Ansible `--tags`，决定**对哪个软件/操作做**：22 个组件 tag、7 个操作 tag、4 个生命周期 tag、7 个 `system-checks.*` 子 tag。
- 两者组合：`./deploy.sh prechecks -t etcd` = 只跑 etcd 的 `precheck.yml`。

### 0.2 role 内的 task 分发（ADR-42）

每个 `roles/<role>/tasks/main.yml` 只有一行：

```yaml
- ansible.builtin.include_tasks: "{{ winter_ops_action | default('deploy') }}.yml"
```

所以 action 直接决定加载哪个 task 文件：`precheck` → `precheck.yml`，`deploy` → `deploy.yml`。
部分 role 还有 `ha.yml` / `scale-out.yml` / `migrate.yml` 等，由**操作 tag**（不是 action）在 site.yml 里直接指向。

### 0.3 三种动作的定义

| 动作 | 含义 | 是否只读 | 典型命令 |
|---|---|---|---|
| **检查**（prechecks） | 部署前的前置条件校验，不装包、不写文件、不改服务 | 是（`changed_when: false`） | `./deploy.sh prechecks -t postgresql` |
| **部署**（deploy） | 收敛到目标状态：装包、渲染配置、启服务、健康等待 | 否（幂等） | `./deploy.sh deploy -t postgresql` |
| **操作**（operation） | 事务性动作：HA 切换、扩缩容、迁移、卸载 | 否（有副作用） | `./deploy.sh deploy -t postgresql-scale-out -e '...'` |

系统级预检（`system-checks`）是**全局预检**：OS 基线、CPU/内存/磁盘、时钟、内核参数、网络、端口、制品可达性，作用于所有主机，不分软件。

### 0.4 检查方式与部署方式的手法（全 role 通用模式）

**检查方式** 只有几种：`ansible.builtin.assert`（断言配置/状态）、`stat` / `command` / `shell`（探测文件、端口、服务）、`uri`（探测 HTTP 健康端点）、`find`（找离线 RPM/制品）、`slurp`（读控制机文件）。全部 `changed_when: false`。

**部署方式** 的标准套路（不是每个 role 都有全部步骤）：
1. 断言前置条件（发行版、配置、密码长度、制品存在）
2. 收集现状（`rpm -qa` / `stat` / `command`），只装缺失的（离线站点盲装 dnf 会卡死）
3. 从内部 repo（`repo_nginx.base_url`）拉取 tarball/RPM/wheel，校验后落盘
4. 建服务账号、目录，设置权限
5. 渲染配置 / systemd unit（模板在 `roles/<role>/templates/`）
6. handler 立即应用（`meta: flush_handlers`）
7. `systemd: enabled+started`
8. 防火墙 / SELinux 标签（仅对外端口）
9. 健康检查等待（`uri` 探端点 / `until` 轮询）
10. `debug` 打印结果

---

## 1. 系统层 role（4 个）

### system-checks（tag: `system-checks`）
- **检查什么**：OS 基线（CentOS Stream 9）、CPU/内存/磁盘阈值、时钟偏移、内核参数、网络解析、端口占用、制品 URL 可达性。
- **检查方式**：`import_tasks` 分 7 个子类，各自 `assert` + `command`；可用子 tag 单独跑，如 `-t system-checks.os`。ADR-64：全部严格，失败即停。制品探测强制（`prechecks.artifact_targets` 必配）。
- **部署什么**：无。部署动作仅打印"skipped"。
- **部署方式**：不适用（只读 role）。

### os-init（tag: `os-init`）
- **检查什么**：RedHat 家族、包列表/chrony 配置合法、NTP 项无空白、chrony 父目录存在、`chronyd` unit 可用。
- **检查方式**：`assert` 校验、`stat` 探测目录、`systemctl cat chronyd`（只读）。
- **部署什么**：基础包（python3/pip/curl/wget/chrony，只装缺失）、`chrony.d/winter.conf`、把 include 写进 `/etc/chrony.conf`、启动 chronyd。podman 不在这里（独立 role）。
- **部署方式**：`rpm -qa` 收集已装包 → `dnf` 只装差集 → `lineinfile` 加 include → `systemd` 启服务 → `chronyc` 报告同步状态。

### podman（tag: `podman`）
- **检查什么**：podman 二进制存在、可运行、版本。
- **检查方式**：`command -v podman` / `podman version` + `assert`。
- **部署什么**：podman 包（从 OS repo，只装缺失）。
- **部署方式**：收集已装 RPM → `dnf` 装差集 → 验证二进制。

### bootstrap（tag: `bootstrap`）
- **检查什么**：无独立 precheck（依赖 system-checks 全局预检）。
- **部署什么**：winter sysctl profile、加载 `br_netfilter`、数据盘文件系统（显式开启且为空才格式化）、挂载点、`/etc/fstab`、挂载数据盘。
- **部署方式**：`lineinfile` 写 sysctl → `modprobe` → `stat`/`blkid` 判断盘状态 → `mkfs.xfs`（受控）→ `fstab` + `mount`。

---

## 2. 基础设施 role（6 个）

### repo-nginx（tag: `repo-nginx`）
- **检查什么**：配置合法、控制机制品源目录存在且为目录、SHA256SUMS 清单存在、8082 端口空闲或已被 nginx 占用。
- **检查方式**：`stat`（本地/远端）、`ss`/`command` 探端口 + `assert`。
- **部署什么**：nginx、SELinux 端口标签、`/var/lib/winter/www/repo` 发布目录、同步 rpm/tarball/pip、repo 站点配置、防火墙。
- **部署方式**：`dnf` 装 nginx → `synchronize`/`copy` 制品 → 渲染站点 → `nginx -t` → 重载 → `curl` 自检。

### etcd（tag: `etcd`）
- **检查什么**：无独立 precheck（端口由 system-checks 全局检查）。
- **部署什么**：etcd/etcdctl 静态二进制（内部 repo）、数据目录、systemd unit、集群子网防火墙、等集群健康。
- **部署方式**：`get_url` 拉取 → `unarchive`/`copy` → 渲染 unit → `systemd` → `etcdctl endpoint health` 等 quorum。

### postgresql（tag: `postgresql`；操作 tag: `postgresql-ha/scale-out/scale-in/migrate`）
- **检查什么**：发行版、配置/密码、repo 地址、控制机离线 RPM 存在、5432 端口空闲或已属 postgres。
- **检查方式**：`assert`、`find` 找 RPM、`ss` 探端口。
- **部署什么**：系统 PG 17（仅未检测到实例时安装）、数据目录、`winter` 库与应用账号、可选 tune。
- **部署方式**：`rpm -qa` 检测 → 无实例才 `dnf install` → `systemd` → 等连接 → `postgresql` 模块建 role/db → 报告。
- **操作方式**：`ha.yml`/`scale-out.yml`/`scale-in.yml`/`migrate.yml` 由各自操作 tag 触发，通过 `include_role` 编排 etcd/Patroni/HAProxy。迁移是 stop-the-world。

### patroni（tag: `patroni`）
- **检查什么**：无独立 precheck。
- **部署什么**：pip3、Patroni（离线 wheel，不访问 PyPI）、`patroni.yml`、`post_bootstrap` 脚本、systemd unit、PG/REST 端口防火墙。
- **部署方式**：`dnf` 装 pip → `pip install --no-index` 装 Patroni → 渲染配置 → `systemd` → 等 REST API → `patronictl` 查集群状态。

### haproxy（tag: `haproxy`）
- **检查什么**：无独立 precheck。
- **部署什么**：HAProxy RPM（本地安装，不访问远端 repo）、配置、SELinux 标签、入口端口防火墙。
- **部署方式**：`dnf localinstall` → 渲染配置 → `haproxy -c` 校验 → `systemd` → 查询当前 primary。

### nginx（tag: `nginx`；操作 tag: `application-ha` 部分）
- **检查什么**：发行版、配置、80/443 端口、站点数据父目录可写。
- **检查方式**：`assert`、`ss` 探端口、`stat` 探目录。
- **部署什么**：nginx、SELinux 反向代理放行、防火墙、站点目录、自签证书（仅首次）、占位首页、`winter.conf`、健康检查端点。
- **部署方式**：`dnf` 装 nginx → `openssl` 自签 → 渲染站点 → `nginx -t` → `meta: flush_handlers` → 探健康检查。

---

## 3. 监控栈 role（5 个，ADR-59/60 各自独立）

共享模式（适用于 victoriametrics / vmalert / victorialogs / alertmanager / grafana）：
- **检查方式**：`uri` 探各组件健康端点（`/health`、`/-/healthy`、`/api/health` 等）+ `assert`；VM 总 role 还检查端口占用、tarball 存在、Grafana 密码。
- **部署方式**：从内部 repo 拉 tarball → 校验 → 解压 → 标记（marker 随版本变化）→ 只装变化的二进制 → 渲染配置/规则/systemd unit → `systemd` → 等健康。 Grafana 装整个目录（含前端静态资源）。

| role | 检查什么 | 部署什么 |
|---|---|---|
| **victoriametrics** | 栈启用、Grafana 密码、5 组件 tarball 齐、端口、配置父目录 | 5 组件二进制、服务账号、数据/配置/规则目录、Alertmanager 配置、vmalert rules、Grafana 配置/数据源、systemd unit |
| **vmalert** | 健康端点 | 二进制、告警规则、unit |
| **victorialogs** | 健康端点 | 二进制、unit |
| **alertmanager** | 健康端点 | 二进制、配置、unit |
| **grafana** | 健康端点 | 目录、配置、数据源、unit |

监控栈操作 tag：`victoriametrics-scale-out` / `victoriametrics-scale-in`（编排 VM 副本注册/摘除）。

---

## 4. 应用与网络 role（4 个）

### winter-server（tag: `winter-server`）
- **检查什么**：启用、配置合法、密钥长度、副本数与 DB 地址匹配、二进制在控制机/repo 存在、8081 端口。
- **检查方式**：`assert`、`stat`、`ss`、repo URL 探测。
- **部署什么**：Go 二进制、`server.env`（含密码，0640）、systemd unit、防火墙、SELinux 标签。
- **部署方式**：`get_url` 拉二进制 → 同目录 `mv` 避免 ETXTBSY → 渲染 env → `systemd` → 探 `/healthz`。多副本时自动判断是否走 HAProxy DB 入口（5434）。

### harbor（tag: `harbor`；操作 tag: `application-ha` 部分）
- **检查什么**：启用、mode 合法、hostname/端口/凭据、离线安装包、Docker 与 docker-compose、容器运行时前置、80 端口。
- **检查方式**：`assert`、`stat`、`command -v`、`ss`。
- **部署什么**：目录、数据卷（builtin）或 NFS 挂载（external）、harbor.yml、加载镜像、`docker-compose up -d`。
- **部署方式**：`get_url` 拉离线包 → 解压 → 渲染 harbor.yml → `docker load` → `docker-compose up` → 等健康端点。

### named（tag: `named`）
- **检查什么**：配置、拓扑、主/从角色、离线 RPM、53 端口、防火墙工具。
- **检查方式**：`assert`、`find`、`ss`、`command`。
- **部署什么**：BIND 9、主从 zone、named.conf、A 记录（含 VIP）、systemd-resolved 让出 53 端口、防火墙。
- **部署方式**：`dnf` 或从本地 RPM 装 → 释放 systemd-resolved stub → 渲染 zone → `named-checkconf` → `systemd` → `dig` 本地解析验证。

### winter-agent（tag: `winter-agent`）
- **检查什么**：无独立 precheck；部署时验 CA、制品存在。
- **部署什么**：服务账号、目录、CA/私钥/证书（或本地生成 CSR）、二进制、env、unit、sudo 白名单。
- **部署方式**：`get_url` 拉二进制 → 本地生成密钥/CSR → 渲染配置 → `systemd` → 验证 active + 报告 enrollment 状态。

---

## 5. HA / LVS role（3 个）

### keepalived（tag: `keepalived`）
- **检查什么**：HA 启用、VIP 配置、VRRP 密码、网卡存在、Director/RealServer 不重叠、LVS 前置、VIP 与 RS 的 L2 可达、`ip_vs` 模块可加载。
- **检查方式**：`assert`、`ip` 命令、`ping`、`modprobe -n`。
- **部署什么**：keepalived、ip_vs 模块、健康检查脚本（Nginx/LVS）、keepalived.conf、unit。
- **部署方式**：`dnf` 装 → 渲染配置 → `systemd` → 打印摘要。

### lvs-director（tag: `lvs-director`）
- **检查什么**：断言本机是 Director。
- **部署什么**：发现 RealServer/VRRP peer、强制 LVS 模式、keepalived + LVS 配置、健康检查脚本。
- **部署方式**：复用 keepalived role 的部署步骤，注入发现的后端列表。

### lvs-realserver（tag: `lvs-realserver`）
- **检查什么**：断言本机是 RealServer。
- **部署什么**：ARP 抑制 sysctl、loopback VIP helper 脚本 + unit、启动 VIP 服务。
- **部署方式**：`sysctl` → `systemd` → 验证 VIP 在 lo 上。

---

## 6. 生命周期 / 操作 role（4 个）

| role | 检查什么 | 做什么 | 方式 |
|---|---|---|---|
| **verify** | 验收：各组件服务状态、HTTP 端点、PG 入口、清单写入 | 不部署，只读验收并写出 deployment manifest | `uri`/`systemctl`/`debug` + `copy` 清单 |
| **reconfigure** | `validate.yml`：端口唯一性、保留期下限等配置合法性 | 校验后重新收敛；无独立部署 task | `assert` + include 其他 role 的 deploy |
| **upgrade** | `validate.yml`：制品清单、版本计划 | 校验制品 → 收敛到 pinned 版本 → 重跑验收 | `slurp`/`copy` 清单 + `include_role` |
| **uninstall** | 校验 destroy 选项（数据默认保留） | 发现平台 unit → 停服 → 删 unit/配置/二进制 → 关闭防火墙规则 → 可选删账号与数据目录 | `systemd`/`file`/`shell`，数据清理需显式 opt-in |

---

## 7. 命令速查（按依赖顺序）

```bash
# 系统层
./deploy.sh prechecks -t system-checks
./deploy.sh deploy -t os-init
./deploy.sh deploy -t podman
./deploy.sh deploy -t bootstrap

# 基础设施
./deploy.sh deploy -t repo-nginx          # 必须最先，其他组件从这里拉制品
./deploy.sh deploy -t etcd
./deploy.sh deploy -t postgresql
./deploy.sh deploy -t patroni
./deploy.sh deploy -t haproxy
./deploy.sh deploy -t nginx

# 监控
./deploy.sh deploy -t victoriametrics,vmalert,victorialogs,alertmanager,grafana

# 应用与网络
./deploy.sh deploy -t winter-server
./deploy.sh deploy -t harbor
./deploy.sh deploy -t named
./deploy.sh prechecks -t keepalived && ./deploy.sh deploy -t keepalived
./deploy.sh deploy -t lvs-director,lvs-realserver

# 验收
./deploy.sh verify
```

> 更多示例（含全部操作 tag 与 `-e` 参数）见 `./deploy.sh --help` 的 Examples。
