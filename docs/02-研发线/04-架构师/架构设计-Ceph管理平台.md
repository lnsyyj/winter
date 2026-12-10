# Ceph 管理平台 · 架构设计（v0.2）

| 项目 | 内容 |
| --- | --- |
| 文档归属 | 架构师（Architect） |
| 状态 | 目标设计已定稿 · 实现状态见 [§15](#15-实现状态与偏差2026-12-10) |
| 版本 / 日期 | v0.2 / 2026-12-10（v0.1 草案 2026-11-07） |
| 输入 | 初版设想图、[PRD](../../01-产品线/01-产品经理/PRD-Ceph管理平台.md) |
| 配套 | [架构决策与权衡分析](架构决策与权衡分析.md)（**必读**：设计理由、优点、缺点、弊端） |
| 文档规范依据 | [《软件行业岗位全景图》](https://lnsyyj.github.io/posts/software-industry-job-roles/) 第 ④ 岗：架构师的产出为「架构设计 + trade-off 记录」 |

> 本文回答「系统怎么搭」；「为什么这么搭、代价是什么」全部放在权衡分析文档，避免自卖自夸。

---

## 1. 设计目标与约束

### 1.1 目标（按优先级）

| 优先级 | 目标 | 架构含义 |
| --- | --- | --- |
| G1 | **数据面零影响** | 控制面与数据面彻底解耦，平台全挂不影响 Ceph 读写 |
| G2 | **长操作可恢复、可追溯** | 一切变更走异步任务 + 状态机 + 审计，不做同步 HTTP 长调用 |
| G3 | **多集群、可扩展** | 控制面无状态，元数据模型支持 Region/AZ/Cluster 三级 |
| G4 | **离线可搬运**（原「内网 / 离线可交付」） | 有网环境制包 → 搬运 → 现场远程安装；目标环境零外网依赖、不编译（[ADR-14](ADR-14-离线交付模型.md)） |
| G5 | **最小权限与防误操作** | 参数化白名单任务，不提供自由 shell |
| G6 | **交付可控**（原「部署单元尽量少」） | 一次交付、可重复、失败可回滚；组件数量不设上限，但每个有状态组件必须齐备离线安装 / 升级 / 备份 / 自监控（[ADR-13](ADR-13-放宽部署单元约束.md)） |

> G1/G2 与「交付成本」之间存在张力，但已不再是设计层面的自相矛盾：2026-11-15 G6 由「组件尽量少」改为「交付可控」（[ADR-13](ADR-13-放宽部署单元约束.md)），张力转为可管理的成本，见权衡分析「弊端 B1」。

### 1.2 约束

- 操作系统基线：CentOS Stream 9；容器运行时：podman；Ceph 编排：cephadm；**平台部署编排：Ansible（结构对齐 kolla-ansible，[ADR-17](ADR-17-部署框架.md)）**。
- 已有组件倾向：React（Web）、Golang（Server / Agent）、PostgreSQL、VictoriaMetrics、Grafana。
- 已定项：技术栈 7 项见 [ADR-11](ADR-11-技术栈基线.md)，镜像仓库见 [ADR-16](ADR-16-镜像仓库.md)；**任务队列不引入独立 MQ，用 PG 任务表**（[ADR-36](ADR-36-任务队列去MQ.md)，取代 ADR-12）。
- 未定项：**无**。组件与目标层均已收敛（ADR-11~ADR-21）；剩余为实现层细节 D2 / D6 / D10。
- 假设规模：**基线 20 集群 / 500 节点（PRD §2.1）**；**单套实例设计上限 10,000 节点 / 100 集群 / 单 Region**（[ADR-37](ADR-37-容量模型与规模上限.md)）。**超出上限不在架构层分片，而是部署多套独立实例**（实例之间不共享数据库与连接）；分片方案曾设计后被撤回，见 [ADR-38](ADR-38-Agent通信分片.md)。

---

## 2. 架构总览

### 2.1 分层视图

```mermaid
graph TB
  subgraph L0["接入层"]
    U[浏览器 / 运维]
    NG[Nginx 反向代理<br/>TLS 终止 · Grafana 代理 · 静态资源]
  end
  subgraph L1["控制面 Control Plane（可全部宕机）"]
    S[Server · Golang<br/>REST API / RBAC / 审计 / 任务编排 / 对账 / WS 推送]
  end
  subgraph L2["支撑层 Stateful Services"]
    PG[(PostgreSQL<br/>元数据 任务 审计 凭据密文)]
    VM[(VictoriaMetrics<br/>指标)]
    LOG[(日志系统<br/>Loki / VictoriaLogs)]
    REG[[镜像仓库<br/>Harbor / registry]]
    KMS[[密钥管理<br/>凭据加密密钥]]
    GF[Grafana + vmalert + Alertmanager]
  end
  subgraph L3["执行层（每集群 / 每节点）"]
    AG[Agent · Golang<br/>system / ceph 双能力模式]
    ANS[ansible playbook<br/>OS 初始化]
    CADM[cephadm<br/>集群级编排上下文]
  end
  subgraph L4["被管层 数据面 Data Plane"]
    N1[node-1 · CentOS Stream 9 + podman]
    N2[node-2]
    N3[node-3 / n]
    CEPH[(Ceph 集群<br/>mon / osd / mgr / mds / rgw)]
  end
  CLIENT[业务客户端<br/>RBD / RGW / CephFS]
  U --> NG --> S
  S --> PG
  S --> VM
  S --> LOG
  S --> GF
  S --> KMS
  AG --> ANS
  AG --> CADM
  CADM --> REG
  CADM --> CEPH
  ANS --> N1
  CEPH --- N1
  CEPH --- N2
  CEPH --- N3
  CLIENT -. 直连 IO，完全绕过控制面 .-> CEPH
  N1 -. 指标 / 日志 .-> VM
  N1 -. 指标 / 日志 .-> LOG
```

**最重要的一条线**是右下角那条虚线：业务客户端的 IO **永远不经过控制面**。控制面只做「看、管、记」。

### 2.2 相对设想图的调整（Change Log）

| # | 设想图 | 本设计 | 理由 |
| --- | --- | --- | --- |
| C1 | `server → cephadm` 直连调用 | 改为 `server → 任务队列 → Agent → cephadm` | 建集群/扩容是分钟级长事务，同步调用会超时、丢进度、无法重试；异步任务才能做状态机、审计与断点续跑 |
| C2 | `cephadm` 画在中心，连镜像仓库与所有 node | 改为**集群级执行上下文**，由目标节点上的 Agent 驱动 | cephadm 是「一套集群一套状态」，不是全局中心服务；中心化会造成跨集群状态串扰与单点 |
| C3 | `server-system-agent-1` / `server-ceph-agent-1` 两个独立组件 | **保留能力边界，合并为一个二进制的两种运行模式**（`--capability=system\|ceph`） | 两者都运行在被管节点、都需要高权限，拆两个进程并不真正缩小权限面，却让部署、鉴权、升级翻倍；能力白名单才是真正的隔离手段 |
| C4 | 消息队列标注 `queue? rabbitmq? redis? Kafka?` | **不引入独立 MQ**：任务表即队列（PG + `SKIP LOCKED` + 租约），见 [ADR-36](ADR-36-任务队列去MQ.md) | 任务可靠性靠「状态落库 + 租约回收 + 幂等」，而不是靠多一个中间件；状态只有一份才不会漂移 |
| C5 | 日志系统仅有方框 | 纳入统一检索，与任务日志、审计日志分层 | 排障需要「一次任务 → 步骤日志 → 节点日志」的可追踪链路 |
| C6 | VictoriaMetrics / Grafana 直接前台集成 | Grafana 经反向代理统一鉴权；告警引入 vmalert + Alertmanager | 防止绕过平台 RBAC 直接看别的集群面板；补齐 Prometheus 规则生态 |
| C7 | 无凭据与安全层 | 新增密钥管理 + Agent↔Server mTLS + 命令白名单 | Agent 具备 root 级执行能力，是最高价值攻击面 |
| C8 | 无状态对账 | 新增 Reconciler（对账器） | 平台 DB 状态与 Ceph 真实状态必然漂移，必须主动对账而非假设一致 |
| C9 | PostgreSQL 连到所有组件 | 明确**只存元数据 / 任务 / 审计**，指标与日志不入库 | 避免把时序数据塞进关系库导致膨胀 |

---

## 3. 组件职责

| 组件 | 技术 | 职责 | 不负责 |
| --- | --- | --- | --- |
| Web | React + TS | 控制台、向导、任务进度、Grafana 面板承载 | 不直连 Ceph、不直连 DB |
| Server | Golang | REST/WS、RBAC、审计、任务编排 DAG、状态对账（唯一 driver：agent，ADR-35）、凭据加解密、告警关联 | 不执行任何节点命令、**不直连任何 Ceph 端点**（不碰 mgr REST / cephadm / ceph CLI） |
| PostgreSQL | PG 16+ | 集群/主机/用户/角色/任务/审计/凭据密文 | 不存指标、不存大段日志 |
| Agent | Golang 单二进制双模式 | **交付期预装**；心跳注册、拉取任务、执行白名单参数化命令、回报步骤日志与状态、本地跑预检、本地生成密钥与轮换证书（私钥不出节点，ADR-28） | 不接受任意命令、不主动连 DB、不负责自身安装（由交付期 ansible 完成） |
| ansible（交付期） | ansible-core（`deploy/`） | 交付阶段预装 Agent、批量注册证书、下发 registry CA 与配置 | **不参与运行期**；平台不持有其 SSH 凭据（ADR-35） |
| cephadm | Ceph 官方 | 集群 bootstrap、服务编排、OSD 部署、升级 | 不作为常驻中心服务 |
| 镜像仓库 | Harbor / registry | Ceph 镜像、Agent 镜像、离线制品 | 不承担业务制品 |
| VictoriaMetrics | VM + vmalert | 指标存储、PromQL 查询、告警规则求值 | 不做业务数据存储 |
| 日志 | VictoriaLogs | 任务日志、Agent 日志、访问日志 | 不替代审计日志 |
| Grafana | 官方镜像 | 面板展示（经反代鉴权） | 不作为权限判定点 |
| Nginx | 反代 | TLS 终止、静态资源、Grafana 代理、限流 | 不含业务逻辑 |

---

## 4. 技术选型

### 4.1 选型现状

> ✅ **已确认** = 2026-11-15 项目负责人确认，见 [ADR-11](ADR-11-技术栈基线.md)；其余为建议值，待对应决策项拍板，**不得写成结论**。

| 领域 | 选择 | 状态 | 理由 | 备选 | 主要风险 |
| --- | --- | --- | --- | --- | --- |
| 前端 | React + TypeScript | ✅ 已确认 | 团队既定；生态成熟；Grafana 面板嵌入方便 | Vue | 嵌入 iframe 的鉴权与样式割裂 |
| 控制面 | Golang | ✅ 已确认 | 单二进制、并发模型适合大量长连接/任务、静态部署简单 | Java / Python | 生态内 Ceph SDK 弱，多数靠 CLI |
| 关系库 | PostgreSQL | ✅ 已确认（主版本待 DBA） | 图中既定；JSONB 适合存任务参数与 Ceph 原始状态；advisory lock 可做集群级互斥 | MySQL | 需自己做分区与审计表冷热分离 |
| 任务队列 | **不引入独立 MQ**：PG `tasks` 表 + `SKIP LOCKED` | ✅ 已确认（ADR-36，取代 ADR-12） | 状态单一真相、少一个组件、少 2C/2G/20G；内部平台任务量低，PG 足够 | RabbitMQ（语义完备但两份状态）、NATS JetStream、Kafka、Redis Stream | 自己实现租约/重投；PG 写放大；失去 MQ 管理 UI |
| 镜像仓库 | **Harbor（自建在管理面）** | ✅ 已确认（ADR-16） | 镜像 GC、漏洞扫描、robot 只读凭据、配额；作为镜像唯一来源，供应链可追溯 | registry:2（无 GC/扫描）、对接客户现有仓库 | 单点；磁盘随版本增长需 GC；Trivy 漏洞库需离线更新 |
| 指标 | VictoriaMetrics + vmalert | ✅ 已确认（ADR-18） | 资源省、兼容 Prometheus remote_write / PromQL 主体；与日志同栈 | Prometheus + Thanos | 与 Prometheus 规则生态存在边界差异 |
| 告警 | vmalert + Alertmanager | ✅ 已确认（ADR-18） | 唯一告警规则链路，复用 Prometheus 生态规则与通知渠道 | Grafana Alerting（会双发，不选） | 两套告警规则源需统一 |
| 日志 | **VictoriaLogs** | ✅ 已确认（ADR-18） | 与 VM 同栈、一套查询习惯、资源轻 | Loki（生态更广）、ELK（重） | 社区案例少，查询语法需自建 runbook |
| 可视化 | Grafana（反代鉴权） | ✅ 已确认（ADR-18） | 面板生态成熟；只做面板，不开 Alerting | 自研图表 | 越权与多租户隔离 |
| 编排 | cephadm + podman | ✅ 已确认 | 官方路径、容器化、无 K8s 依赖 | Rook（引入 K8s，超出范围） | 版本绑定、抽象泄漏 |
| 初始化 | ansible | ✅ 已确认 | 图中既定，幂等、易审计 | SaltStack | playbook 版本管理 |
| OS | CentOS Stream 9 | ✅ 已确认（锁定 minor） | 图中既定 | Rocky / Alma | Stream 滚动更新带来兼容风险 |
| 部署框架 | Ansible，结构对齐 kolla-ansible | ✅ 已确认（ADR-17） | inventory 表达拓扑、单一 group_vars、分阶段 playbook、role 粒度=组件；prechecks 只读 | 零散手写 playbook、Terraform、K8s Operator | 自建框架易退化成脚本；须守住「幂等 + 配置单一入口」 |
| 认证源 | 本地账号（Argon2id）+ **可选 LDAP（配置项）** | ✅ 已确认（ADR-22） | 默认只开本地，客户填配置即可接目录服务；本地管理员始终保留作 break-glass | OIDC（V1 后评估）、多 LDAP 并存 | 组映射配错会导致「能登录但无权限」；目录服务故障只影响 LDAP 用户 |

> 已确认项的版本策略、放弃项与推翻条件全部记录在 [ADR-11](ADR-11-技术栈基线.md)，本节只保留摘要，避免两处各自演化。

### 4.2 明确不选

- **Kafka**：为 20 集群规模引入 ZooKeeper/KRaft 级别的运维成本，收益为负。
- **Redis 当可靠队列**：AOF/持久化语义与任务「不丢」要求不匹配；可作缓存，不作任务底座。
- **Rook / Kubernetes**：会引入一整套 K8s 运维体系，与「一次交付、一条命令」冲突；作为 V2+ 的另一个产品形态评估。
- **Server 直连 SSH 执行命令**：鉴权、审计、密钥轮换、连接风暴都难控，改用 Agent 拉模式。

---

## 5. 关键链路

### 5.1 新建集群（任务 DAG）

```mermaid
sequenceDiagram
    participant W as Web
    participant S as Server
    participant DB as PostgreSQL<br/>(任务表即队列)
    participant A as Agent（交付期已预装）
    participant C as cephadm / Ceph

    W->>S: POST /v1/clusters（选池中节点 / 网络 / 版本 / 仓库）
    S->>DB: 集群 + 任务 DAG 落库(PENDING) + 审计
    Note over S,A: 节点已在未分配池（Agent 常驻），纳管时绑定到 cluster
    A->>S: Agent 长连接就绪（mTLS）
    S->>DB: step-1 取任务（SKIP LOCKED，写 leased_until）
    S->>A: 派发 step-1（预检）
    A->>A: 本地跑 precheck（OS / NTP / 磁盘 / podman / 源可达，只读）
    A-->>S: 检查结果
    S->>DB: 步骤状态 + hosts.cluster_id 绑定
    S->>A: 派发 step-2（初始化）
    A->>A: 装 podman / 下发 registry CA 与凭据 / 写集群配置
    A-->>S: 完成
    S->>A: 派发 step-3（bootstrap）
    A->>C: cephadm bootstrap（自行 pull 镜像）
    C-->>A: FSID
    A-->>S: FSID + 步骤日志
    S->>DB: 回写 fsid / 凭据密文
    S->>A: 派发 step-4~6（add hosts / OSD / 服务）
    A->>C: ceph orch apply / osd create
    C-->>A: ceph -s
    A-->>S: SUCCEEDED
    S->>DB: step-7 验收 HEALTH_OK
    S-->>W: WS 推送进度 → 完成
    Note over S,A: 任一步失败 → FAILED + 保留现场 + 人工重跑开新单
```

**只有一个执行者：Agent**（[ADR-35](ADR-35-Agent预装与零SSH.md)）

- 节点在**交付期**已由 ansible 装好 Agent 并完成注册，因此纳管时**不存在「节点还没有 Agent」的窗口**；
- 原 `executor=runner`（管理面 SSH）**已取消**，`tasks.executor` 只取 `agent`；
- 平台运行期**不持有任何 SSH 凭据**、不建立 SSH 通道（TC-29 验收）；
- 预检改由 Agent 本地执行（Go 实现），检查项与 `deploy/roles/prechecks` 保持一致，用契约测试防漂移。

### 5.2 任务下发与执行语义

- **通信**：Agent 主动向 Server 发起 mTLS 长连接，Server 不反向连节点 → 天然适配 NAT / 内网 / 防火墙单向放行。多副本时任务按「本地连接优先」领取，Agent 迁移后由租约回收兜底（[ADR-37](ADR-37-容量模型与规模上限.md)）。
- **派单与租约**：无独立 MQ（ADR-36）。Server 用 `SELECT ... FOR UPDATE SKIP LOCKED` 取 `PENDING` 任务，派单时写 `leased_until`；Agent 心跳续租，超时未续则回收重派并 `attempt_count++`；**派单与状态迁移在同一事务**。
- **心跳**：Agent 10s 心跳，上报在线状态、版本、能力集。**心跳只更新内存，30s 批量落库一次**（1,000 msg/s 时约 333 行/s）；离线判定也走内存分片扫描（每秒 1/30），不查库（[ADR-37](ADR-37-容量模型与规模上限.md)）。
- **幂等**：每个步骤带 `idempotency_key = cluster_fsid + task_type + normalized_params`，Agent 本地记录最近执行结果，重复投递直接返回上次结果。
- **互斥**：同一集群同一资源类别的变更任务用 PostgreSQL advisory lock 加集群级互斥，避免并发改 OSD。
- **超时 / 取消**：每步有超时；取消只作用于 `PENDING/RUNNING` 中尚未提交不可逆动作的步骤，已提交步骤不回滚。
- **失败处理**：瞬时错误按退避自动重试（1s→5s→30s→2min→10min，最多 5 次），超限进死信并告警；**人工重跑开新任务**（`parent_task_id` 串链），原任务状态不变（[ADR-25](ADR-25-任务状态机.md)）。

**任务状态机**（详见 [ADR-25](ADR-25-任务状态机.md)）：

```mermaid
stateDiagram-v2
    [*] --> PENDING
    PENDING --> RUNNING: Agent 领取
    PENDING --> CANCELED: 未开始即取消
    RUNNING --> SUCCEEDED: 全部步骤成功
    RUNNING --> FAILED: 步骤确定性失败
    RUNNING --> DEAD_LETTER: 重试超限
    RUNNING --> CANCELED: 仅未提交不可逆动作
    FAILED --> [*]
    DEAD_LETTER --> [*]
    SUCCEEDED --> [*]
    CANCELED --> [*]
```

**状态机约束**：单向流转，仅允许 `RETRYING → RUNNING` 回流；每次迁移写事件（操作者/时间/原因）；**不加** `PAUSED` / `BLOCKED` / `WAITING_APPROVAL`——「卡住」用 `last_progress_at` + 超时告警表示，不新增状态。

> **「卡住」的两个必配项**（ADR-25，缺一不可）：① 任务列表与详情必须显示「最后进展时间」（如「3 分钟前」），否则界面上看不出它停了；② 告警阈值**按任务类型分别配置**（镜像拉取 30 分钟 / 普通步骤 5 分钟 / 整任务 2 小时），一个统一阈值要么误报要么漏报。

### 5.3 状态对账（Reconciler）

```mermaid
flowchart LR
  A[定时 30s] --> B[按集群分片拉取 ceph -s / 拓扑]
  B --> C{DB 期望状态 vs Ceph 实际状态}
  C -- 一致 --> D[更新 last_sync_at]
  C -- 漂移 --> E[标记 drift, 生成告警/事件]
  E --> F[页面显示实际状态优先 + 采集时间]
  F --> G[人工或策略触发修复任务]
```

**原则**：`ceph -s` 的真实状态**永远优先于** DB 中的期望状态展示；DB 只用于流程与审计，不作为真相来源。

### 5.4 监控、日志与告警链路

```
① 指标
Ceph mgr prometheus 模块 / node-exporter / ceph-exporter
   → VM agent（remote_write 或 scrape）→ VictoriaMetrics
   → vmalert（Prometheus 兼容规则）→ Alertmanager

② 日志（Server 不代理字节，ADR-33）
Agent（任务步骤 stdout/stderr + 服务日志）──HTTP JSON──┐
Server 结构化 JSON 日志 ──────────────────────────────┤→ Nginx（mTLS 校验 + 注入身份头）
vmalert / Alertmanager 日志 ─────────────────────────┘        → VictoriaLogs
任务详情页 ──log_ref + trace_id──────────────────────────────→ VictoriaLogs

③ 告警回流
Alertmanager → webhook（HMAC 签名）→ Server /internal/alerts
   → 按 fingerprint 幂等写 alert_events → 关联 cluster/region → WS 推送告警中心

④ 面板
Grafana → 经 Nginx 反代（注入统一鉴权头）→ 查询 VictoriaMetrics
```

**三条边界**（[ADR-33](ADR-33-日志与告警链路.md)）：

- **日志不进 Server**：日志量与 API 不是一个量级，转发等于给主路径加瓶颈；鉴权用 Agent 的 mTLS 证书，不另造令牌。
- **日志不可用不阻塞任务**：任务成败由 DB 状态决定；VL 挂了只影响「看日志」，UI 要明确提示「日志不完整」而不是报任务失败。
- **告警可丢、审计不可丢**：Alertmanager 会重发，所以告警走幂等 webhook；审计是另一条路（ADR-29）。

---

### 5.5 认证与会话（含可选 LDAP）

```mermaid
sequenceDiagram
    participant U as 浏览器
    participant N as Nginx
    participant S as Server
    participant DB as PostgreSQL
    participant L as LDAP（可选）

    U->>N: POST /v1/auth/login
    N->>S: 转发（限流：用户名 + IP，跨 provider 共用计数）
    S->>DB: 查 users（本地账号？）
    alt 本地账号命中
        S->>S: Argon2id 校验
    else 启用 LDAP
        S->>L: bind 服务账号 → search → 用用户凭据 re-bind
        L-->>S: user_dn + 所属组
        S->>S: role_map 映射角色（未命中 = 无权限）
        S->>DB: JIT 建用户（idp=ldap, subject=dn）
    end
    S->>DB: 写 refresh_tokens（只存哈希）
    S-->>U: Set-Cookie access(JWT 15m) + refresh(7d)<br/>HttpOnly/Secure/SameSite=Lax + CSRF token
    U->>N: 后续请求（自动带 Cookie）
    N->>S: 透传
    S->>S: 验签 + exp
    S->>DB: 比对 users.token_version（缓存 ≤30s）与 jti 黑名单
    S-->>U: 200（角色取自 JWT）
    Note over S,DB: 登出/踢单会话 → jti 入黑名单；改密码/改角色/踢全部 → token_version+1
```

**要点**：access 是 JWT（**不查会话表**），refresh 是不透明串（存哈希）。撤销靠 **`token_version`（全员）+ jti 黑名单（单会话）**，两者都可缓存，因此**踢人有 ≤30s 窗口**——可配置为 0 换取即时，但那就退化成每请求查库（[ADR-34](ADR-34-会话JWT方案.md)）。角色放在 JWT 里，改角色时靠 `ver` 强制失效，**这是唯一防线**。

### 5.6 纳管已有集群（同一通道，两种权限档）

```mermaid
flowchart TD
  A[纳管向导：从未分配池选节点 + 选 cluster] --> B{授予哪种权限档？}
  B -- "读写" --> C[capability = managed<br/>Agent 可执行写任务]
  B -- "只读" --> D[capability = limited<br/>Agent 只给只读 cephx key + 采集能力]
  C --> E[step-1 预检 → step-2 绑定 hosts.cluster_id]
  D --> E
  E --> F{收到写任务？}
  F -- limited --> G[拒绝：模板级 + 集群级双重校验]
  F -- managed --> H[正常进任务队列]
```

| 权限档 | 前置条件 | 能力 | 采集 |
| --- | --- | --- | --- |
| `managed` | 节点已预装 Agent（交付期完成） | 全写（白名单任务） | Agent |
| `limited` | 同上 + 只给只读 cephx key | **只读**（写任务在模板级与集群级双重拒绝） | Agent |

**关键变化**（[ADR-35](ADR-35-Agent预装与零SSH.md)）：`limited` 不再依赖 mgr dashboard，也**不再由 Server 直连 mgr**——它是「同一通道、只给只读权限」的档位。代价是**放弃「完全不装 Agent」的客户**，这是明确的能力边界，必须写进售前清单。

**硬约束**：limited 只能配只读 cephx key（禁 `client.admin`）；Server **不接触任何 Ceph 端点**，凭据只下发给 Agent。

### 5.7 Agent 证书生命周期

```mermaid
sequenceDiagram
    participant AN as ansible（交付期）
    participant N as 被管节点
    participant S as Server
    participant DB as PostgreSQL

    Note over AN,N: 交付期（一次性，由实施人员执行 ansible）
    AN->>S: 批量申请注册令牌（绑定 node，TTL 30m）
    S-->>AN: 令牌列表
    AN->>N: 装 podman/Agent + 下发令牌
    N->>N: 本地生成密钥对 + CSR（私钥不出节点）
    N->>S: 提交 CSR + 令牌
    S->>S: 校验令牌（单次/未过期/绑定一致）→ intermediate 签发
    S->>DB: 写 agent_certs（serial / 指纹 / 有效期）
    S-->>N: 返回证书链
    Note over N,S: 此后全部走 mTLS，运行期无 SSH

    Note over N,S: 轮换（运行期，无需 SSH）
    N->>S: 到期前 30 天重新生成密钥 + CSR
    S->>DB: 旧证标 superseded，新证入库

    Note over S,DB: 吊销
    S->>DB: status=revoked + 断开现有连接
    Note over S: 后续握手：链有效但 DB 已 revoked → 拒绝
```

**关键**：注册发生在**交付期**（ansible 批量完成），因此运行期不需要 SSH 窗口；私钥**在节点本地生成**，平台只签发证书；吊销靠「证书链 + DB 状态」双校验，**不依赖 CRL 分发**——空气隔离环境里 CRL 分发经常不成立（[ADR-28](ADR-28-Agent证书体系.md)、[ADR-35](ADR-35-Agent预装与零SSH.md)）。CA 为两层：root 离线、intermediate 在线签发。

### 5.8 审计写入（独立库，两段式）

```mermaid
sequenceDiagram
    participant U as 用户
    participant S as Server
    participant ADB as 审计库（独立）
    participant PDB as 业务库

    U->>S: 提交变更
    S->>S: 鉴权 + 参数校验（脱敏）
    S->>ADB: ① 写 intent（trace_id / actor / action / params）
    alt intent 失败
        S-->>U: 503「审计不可用，操作已拒绝」<br/>（无任何业务副作用）
    else intent 成功
        S->>PDB: ② 业务事务提交
        S->>PDB: ③ 任务落库（PENDING，Agent 拉取）
        S->>ADB: ④ 补写 result（前后快照 / 结果 / 耗时，异步幂等重试）
        S-->>U: 202
    end
```

**要点**（[ADR-29](ADR-29-审计落点.md)）：跨库**没有共同事务**，所以「fail-closed」落在 ① 上——intent 写不进去就不执行；② 之后的结果用幂等补写 + 每日「有 intent 无 result」对账兜底。审计库是**写路径强依赖**，不是可降级组件。防篡改用链式哈希 + 每日尾 hash 外锚。

### 5.9 镜像与制品供给

```mermaid
flowchart LR
  A[Agent 初始化] --> B[下发 Harbor CA 到 certs.d]
  B --> C[通过 cephadm 配置注入 registry 凭据]
  C --> D[每台节点的 cephadm 驱动本地 podman 各自 pull]
  D --> E{镜像就绪？}
  E -- 是 --> F[继续部署，记录 digest]
  E -- 否 --> G[Agent 解析 cephadm 输出与 podman events<br/>命中拉取特征 → image_pull_failed]
  G --> H{瞬时？}
  H -- 是 --> I[整步重试，超时放宽 30min]
  H -- 否 --> J[FAILED + 指引：查 CA / 凭据 / 磁盘]
```

**分工**（[ADR-30](ADR-30-镜像拉取方式.md)）：Harbor 是**唯一镜像来源**；**每台被管节点的 cephadm 驱动本地 podman 各自拉取**（不是中心拉一次再分发），平台只配 registry + CA + 凭据；因此 **Harbor 必须对每一台被管节点可达**，CA 与凭据也要逐台下发；**管理面自身组件镜像仍由 `deploy` 的 `pull` 阶段显式拉**（ADR-17）。不预拉，所以必须靠三件事兜住质量：digest 引用（禁裸 tag）、`image_pull_failed` 错误码、镜像拉取专用超时。

### 5.10 备份与恢复

```mermaid
flowchart LR
  A[每日 02:00 全备 + WAL 连续归档] --> B[pg_dump 业务库 / 审计库]
  B --> C[打包 + 加密]
  D[group_vars / passwords.yml] --> C
  C --> E[本地备份卷 /var/backups/winter]
  E --> F{配置了对象存储？}
  F -- 是 --> G[同步到对象存储]
  F -- 否 --> H[人工拷贝外部介质 + 双人确认]
  I[凭据加密密钥 + CA] --> J[独立介质<br/>绝不与备份包同处]
  E --> K[校验可解包 + 记 sha256 + 写审计]
```

**要点**（[ADR-31](ADR-31-备份与恢复.md)）：备数据库、审计库、密钥、CA、配置；**不备 Harbor 镜像、指标、日志**（可重建）。RPO ≤ 15min、RTO ≤ 2h。最容易翻车的一条：**密钥与备份包物理分离**——同包等于「拿到备份即拿到全部凭据」。恢复后旧会话全部失效、Agent 无需重装（证书仍在节点）。

---

## 6. 部署拓扑

### 6.1 MVP（单机管理面，最小可交付）

```
管理节点 ×1（或 3 台小规格 VM）
  ├─ Nginx + Web 静态资源
  ├─ Server ×1（无状态，可起 2 副本）
  ├─ PostgreSQL ×1（+ 每日 pg_dump）
  ├─ VictoriaMetrics 单节点 + vmalert + Alertmanager
  ├─ VictoriaLogs 单节点（日志）
  ├─ Grafana
  ├─ Harbor（镜像仓库 + Trivy；MVP 单节点，全部镜像经此拉取）
被管节点 ×N（CentOS Stream 9 + podman）
  └─ Agent 单二进制（system + ceph 能力，按标签启用）
```

所有管理面组件以 podman pod / compose 方式交付，离线镜像包一次导入（对应 PRD D6）。

> **交付期角色**：制包机（有网，与目标 OS 同 minor）与安装机（跳板，跑 ansible）都是**临时角色，不进入常驻拓扑**。制包机产出离线包，安装机在现场把制品推到管理节点与被管节点（[ADR-14](ADR-14-离线交付模型.md)）。安装期用 SSH/ansible，运行期仍走 Agent 拉模式。
>
> **安装通道**：安装机（或管理节点）用 Nginx 提供只读内网源（RPM + repodata 双重签名、镜像 tar），节点用 dnf 从 HTTP 拉取，ansible 只负责配 repo 与触发安装（[ADR-15](ADR-15-安装通道.md)）。

### 6.2 V1（管理面 HA）

Server 多副本 + PG 主从（**任务队列随 PG 一起 HA**，无需额外中间件）+ VM 双副本 + Harbor 多副本（外部 PG/Redis）；**控制面仍是「一个逻辑控制面」**，不做跨地域拆分。

### 6.3 V2（多 Region 联邦，若确有必要）

每 Region 部署一套自治控制面，全局视图通过只读聚合层汇总。避免把所有地域的 Agent 长连接拉到中心（跨地域链路不稳定会导致大面积误判离线）。

### 6.4 故障域隔离

| 故障 | 数据面 | 控制面 |
| --- | --- | --- |
| Server / DB 全停 | **不受影响** | 不可管理，Agent 本地缓存待上报状态 |
| Agent 离线 | **不受影响** | 该节点任务暂停，其他节点可用 |
| 镜像仓库不可达 | 不受影响 | 新建/升级受阻，日常运维可用 |
| 监控栈全停 | 不受影响 | 无指标与告警，任务仍可执行（降级） |

---

## 7. 接口约定

| 通道 | 协议 | 用途 |
| --- | --- | --- |
| Web ↔ Server | HTTPS REST + WebSocket | 页面数据、任务进度推送 |
| Server ↔ Agent | **mTLS + gRPC 双向流**（不提供长轮询降级） | 握手、心跳、任务派发、结果回报、分片迁移；详见 [Agent-Server 通信协议](../03-开发工程师/Agent-Server通信协议.md) |
| Agent ↔ Ceph | 本地进程调用（cephadm / ceph CLI / podman） | 全部集群读写，**Server 不参与**（ADR-35） |
| 监控采集 | Prometheus remote_write / scrape | 指标 |
| 告警 | Alertmanager Webhook → Server | 告警入库与关联 |

REST 资源分组（详见 [API 与数据模型设计](../03-开发工程师/API与数据模型设计.md)）：
`/v1/regions` `/v1/azs` `/v1/clusters` `/v1/clusters/{id}/hosts` `/v1/tasks` `/v1/users` `/v1/roles` `/v1/audits` `/v1/alerts` `/v1/credentials` `/v1/system/components`

**约定**：所有变更类接口返回 `202 Accepted + task_id`，不返回同步执行结果。

---

## 8. 数据模型（核心表）

| 表 | 关键字段 | 说明 |
| --- | --- | --- |
| `regions` / `azs` | id, name, parent_id | 自定义三级模型前两级 |
| `clusters` | id, fsid(uk), az_id, name, deploy_mode, capability(managed/limited), ceph_version, image_digest, drift_state(ok/drift), last_drift_at, health, last_sync_at | 集群主表；`capability` = Agent 权限档（ADR-35），`drift_state` 对应 §5.3 |
| `image_inventory` | id, image, digest(uk), ceph_version, source, added_at | 「用过哪些镜像」的追溯表，对应 FR-10（ADR-30） |
| `hosts` | id, cluster_id(**可空 = 未分配池**), hostname, mgmt_ip, labels, agent_status, os_version, **ssh_host_key_fp** | 节点；交付期预装 Agent 后入池，纳管时绑定 cluster（ADR-35）；指纹是公钥信息，允许持久化（ADR-24） |
| `credentials` | id, cluster_id, type(ceph/ceph_key/dashboard), cipher_text, key_id, rotated_at | 只存密文；**只存 Ceph 凭据，不含 SSH 登录凭据**（ADR-24）；limited 用 `ceph_key` 只读（ADR-27） |
| `tasks` | id, cluster_id, type, params_jsonb, status, executor(agent/runner), parent_task_id, cancel_requested_at, last_progress_at, idempotency_key(uk), created_by, started_at, finished_at | 任务主表；`parent_task_id` 只用于人工重跑（ADR-25） |
| `task_steps` | id, task_id, seq, name, status, attempt_count, last_error_code, next_retry_at, compensable, log_ref, output_jsonb | DAG 步骤；`compensable=false` 禁止自动补偿 |
| `agent_certs` | id, node_id, serial(uk), fingerprint, not_before, not_after, status(active/superseded/revoked), issued_by, revoked_at, revoke_reason | 握手时双校验：链 + DB 状态（ADR-28） |
| `ca_state` | id, kind(root/intermediate), cert_pem, key_cipher, not_after, rotated_at | 私钥只存密文；root 离线保存 |
| `audit_intents` / `audit_results`（**审计库**） | intent: id, trace_id(uk), actor, src_ip, action, target_type, target_id, params_redacted, prev_hash, hash · result: id, trace_id, result, error_code, before/after_snapshot, duration_ms, prev_hash, hash | 只追加、按月分区、保留 ≥180 天；链式哈希防篡改（ADR-29） |
| `users` | id, username, password_hash(Argon2id), idp, subject, external_id, status, **token_version**, last_login_at | 本地账号 + LDAP 用户共存；`(idp, subject)` 唯一（ADR-22）；改密码/角色时 `token_version+1`（ADR-34） |
| `refresh_tokens` | id, user_id, token_hash(uk), issued_at, expires_at, revoked_at, client_fp | 只存哈希；一次一换（ADR-34） |
| `token_blacklist` | jti(uk), expires_at, reason | 单会话撤销；TTL 与 access 同寿命，表很小 |
| `roles` / `grants` | 标准 RBAC + scope(region/az/cluster) | 三级授权 |
| `alert_rules` / `alert_events` | 规则模板、关联集群、抑制策略 | 告警 |

> **审计不在业务库**：`audit_intents` / `audit_results` 存独立审计库（[ADR-29](ADR-29-审计落点.md)），业务库只保留 `trace_id` 关联。业务库与应用账号对审计库只有 INSERT 权限。

**不入库**：指标时序数据、原始日志正文（只存 `log_ref`）、Ceph 完整 `ceph -s` 历史快照（只存关键字段 + 对象存储引用）。

---

## 9. 一致性、幂等与并发

| 场景 | 策略 |
| --- | --- |
| 任务重复投递 | `idempotency_key` 唯一索引 + Agent 本地结果缓存 |
| 同一集群并发变更 | PG advisory lock（`hashtext(cluster_fsid)`）；同时保证同一集群只有一个 executor（runner 或 agent）在跑（ADR-23） |
| 长事务失败 | **补偿式 Saga**，不做分布式事务；不可逆步骤标记 `compensable=false`，只允许人工清理后重跑 |
| DB 与 Ceph 漂移 | Reconciler 定时对账，UI 以 Ceph 实际状态为准 |
| Agent 上报丢包 | 步骤状态带单调递增 `seq`，Server 按序合并，乱序丢弃 |
| 任务积压 | `PENDING` 数与最老任务年龄双指标；超阈值（5,000 / 10min）拒绝新批量提交；派发限速默认 100 任务/s（ADR-37） |

---

## 10. 高可用与容错小结

- Server 无状态 → 水平扩展；**access 为 JWT（15 分钟）+ refresh 存 PG**（[ADR-34](ADR-34-会话JWT方案.md)），撤销靠 `token_version` 与 jti 黑名单，踢人有 ≤30s 缓存窗口。
- **容量**：单副本连接上限 5,000，10k 节点需 3 副本；多副本时任务按「本地连接优先」领取，Agent 迁移后由租约回收兜底（[ADR-37](ADR-37-容量模型与规模上限.md)）。
- PG 主从 + 定期备份 + 恢复演练（DBA 职责）。
- 任务表在 PG 中，**重启不丢任务**；靠 `leased_until` 租约回收僵尸任务（[ADR-36](ADR-36-任务队列去MQ.md)）。PG 单点故障期间无法接收新任务。
- Agent 断线重连、本地缓存结果、任务不丢。
- 监控/日志/仓库属于**可降级组件**：全挂时控制台仍应能展示最近一次同步状态并允许执行预定义任务。
- 管理面整体不可用时，保留 Ceph Dashboard 与 SSH 作为最终兜底（PRD §2.2 第 2 条）——**这是平台外的通道，平台自身不持有 SSH 凭据**（ADR-35）。
- **备份**：数据库（业务 + 审计）+ 密钥 + CA + 配置；镜像/指标/日志不备。密钥与备份包物理分离（[ADR-31](ADR-31-备份与恢复.md)）。

---

## 11. 安全架构

详见 [安全与审计设计](../../07-新兴与稀缺线/19-安全工程师/安全与审计设计.md)，此处列架构级约束：

1. **信任边界**：Server 是唯一可信调度方；Agent 只信任带签名与 nonce 的任务；被管节点不信任 Server 下发的自由文本。
2. **传输**：全链路 TLS，Agent ↔ Server 双向 mTLS，证书按节点签发、支持轮换与吊销。
3. **凭据**：静态加密（密钥外置，MVP 可用文件密钥 + 权限收紧，V1 接 KMS/Vault）；明文不出现在 API 响应、日志、审计、前端。
4. **执行**：任务模板白名单 + 参数强类型校验 + 枚举/正则/范围约束 + 参数化执行（不拼 shell 字符串）；禁止 `bash -c` 拼接。
5. **审计**：写**独立审计库**，两段式（intent 同步必达 → result 异步补写）；intent 失败则操作拒绝（fail-closed），result 失败靠幂等重试 + 每日对账兜底；只追加、链式哈希、保留 ≥180 天（ADR-29）。
6. **最小权限**：Agent **一律不以 root 运行**——专用账号常驻，特权动作经 sudo 精确白名单（绝对路径 + 参数形态），禁止 `ALL` 与解释器（ADR-19）。
7. **Grafana 隔离**：禁止直连，经 Nginx 反代注入身份，按 cluster 过滤数据源查询。
8. **认证**：本地账号（Argon2id + HttpOnly 会话 + 登录限流）+ **可选 LDAP**（配置文件开启，强制 TLS、`default_role: none`、本地管理员保留为 break-glass）；**认证与 RBAC 分离**（ADR-22）。
9. **临时凭据**：SSH 登录凭据只存活于任务会话内存，终态即擦除；不走队列、不入日志、页面不回显；多副本用一次性 token 领取（ADR-24）。
10. **节点身份**：Agent 私钥本地生成、永不外传；证书 90 天自动轮换；吊销靠「证书链 + DB 状态」双校验，不依赖 CRL（ADR-28）。
11. **单通道**：**只有 Agent 能触达 Ceph**；Server 不直连 mgr / 不调 cephadm / 不持 SSH 凭据；运行期零 SSH（ADR-35）。

---

## 12. 可观测性（平台自身）

| 信号 | 内容 |
| --- | --- |
| 指标 | API QPS/延迟/错误率、任务成功率与耗时分布、Agent 在线率、对账漂移次数、`PENDING` 数与最老任务年龄、副本连接数偏差 |
| 日志 | 结构化 JSON，带 `trace_id / task_id / cluster_id` 贯穿全链路 |
| 健康 | `/healthz`（进程）、`/readyz`（依赖检查，区分核心/可降级依赖） |
| 告警 | Agent 大面积离线、任务失败率突增、对账漂移持续、凭据即将过期 |

**数据保留与清理**（[ADR-32](ADR-32-数据保留与清理.md)）：保留期是可配置项，但**审计 180 天为硬下限**。默认 日志 30 天 / 指标 30 天 / 任务 90 天 / 会话 7 天。改保留期必须走 `reconfigure` 并打印容量估算——「天数」要到「磁盘」，中间隔着日增体积，不校验就会在几个月后写满盘。

---

## 13. 演进路线与推翻条件

| 阶段 | 变化 |
| --- | --- |
| MVP | 单机管理面、单 Region、无独立 MQ、managed 纳管 + 新建 |
| V1 | 管理面 HA、告警闭环、离线制品、Grafana 统一鉴权 |
| V2 | 多 Region 联邦、LDAP/OIDC、配额、升级与配置回滚 |

**何时需要重新设计**（见权衡分析 §6）：集群规模 > 100 / 需要跨地域自治 / 引入 K8s 作为统一底座 / 平台自身 SLA 要求高于 99.9% / 需要接管数据面。

---

## 14. 架构决策记录（ADR 索引）

状态含义：`Accepted` = 已确认，可作为约束执行，推翻需新 ADR；`Proposed` = 建议，待拍板，**不得当结论引用**；`Rejected` = 评估后未采纳；`Superseded` = 被后续 ADR 取代。

| ADR | 决策 | 状态 | 详见 |
| --- | --- | --- | --- |
| ADR-01 | 控制面与数据面分离，平台不代理 IO | Accepted | 权衡分析 §2 R1 |
| ADR-02 | 所有变更走异步任务机制，禁止同步长调用 | Accepted（队列载体见 ADR-36） | §2 R2 |
| ADR-03 | Agent 拉模式 + mTLS，中心不直连 SSH | Accepted | §2 R3 |
| ADR-04 | 双能力合并为单二进制双模式 | Accepted | §2 R4 |
| ADR-05 | cephadm 定位为集群级执行器而非中心服务 | Accepted | §2 R5 |
| ADR-06 | DB 只存元数据，指标/日志分离；Ceph 实际状态为真相 | Accepted | §2 R6 / §4 B3 |
| ADR-07 | 消息队列选 NATS JetStream（备选 RabbitMQ） | **Rejected**（既定 MQ 方案由 ADR-12→ADR-36 废止） | §2 R7 |
| ADR-08 | 引入 Reconciler 主动对账 | Accepted | §2 R8 |
| ADR-09 | Grafana 经反代统一鉴权，禁止直连 | Accepted | §2 R9 |
| ADR-10 | MVP 单机管理面，HA 延后到 V1 | Accepted | §2 R10 |
| [ADR-11](ADR-11-技术栈基线.md) | 技术栈基线：React+TS / Golang / PostgreSQL / cephadm+podman / ansible / CentOS Stream 9 | Accepted（2026-11-15） | ADR-11 §2 |
| [ADR-12](ADR-12-消息队列选型.md) | 消息队列选 RabbitMQ（非 JetStream） | **Superseded**（→ ADR-36） | ADR-12 §3 |
| [ADR-16](ADR-16-镜像仓库.md) | 镜像仓库：自建 Harbor，节点统一经仓库拉取 | Accepted（2026-11-15） | ADR-16 §2 |
| [ADR-17](ADR-17-部署框架.md) | 部署编排：Ansible 框架，结构对齐 kolla-ansible（不 fork） | Accepted（2026-11-15） | ADR-17 §2 |
| [ADR-18](ADR-18-可观测性栈.md) | 可观测性：VictoriaLogs + 自带 VM/vmalert/Alertmanager/Grafana | Accepted（2026-11-15） | ADR-18 §1 |
| [ADR-19](ADR-19-Agent权限模型.md) | Agent 非 root：专用账号 + sudo 精确白名单 | Accepted（2026-11-15） | ADR-19 §1 |
| [ADR-20](ADR-20-适用下限.md) | 适用下限：≥3 集群或 ≥20 节点（推荐，非门禁） | Accepted（2026-11-15） | ADR-20 §1 |
| [ADR-21](ADR-21-认证源.md) | 认证源：MVP 本地账号，V1 预留 LDAP/OIDC | **Superseded**（→ ADR-22） | ADR-21 §1 |
| [ADR-22](ADR-22-LDAP接入.md) | 认证源：本地账号 + LDAP 可配置（客户自行对接） | Accepted（2026-11-15） | ADR-22 §2 |
| [ADR-23](ADR-23-建集群预检执行者.md) | 建集群预检由管理面 Runner 复用 deploy prechecks 执行 | **Superseded**（→ ADR-35） | ADR-23 §2 |
| [ADR-24](ADR-24-SSH凭据管理.md) | SSH 凭据仅内存态：不落库、不走队列、终态擦除 | Accepted（2026-11-15） | ADR-24 §1 |
| [ADR-25](ADR-25-任务状态机.md) | 自动重试不动任务号，人工重跑开新单 | Accepted（2026-11-15） | ADR-25 §2 |
| [ADR-26](ADR-26-会话存储.md) | 会话存 PG 表，不透明 Session ID（非 JWT） | **Superseded**（→ ADR-34） | ADR-26 §2 |
| [ADR-27](ADR-27-纳管双通道.md) | 纳管双通道：Agent 托管（managed）/ 只读 mgr API（limited） | **Superseded**（→ ADR-35） | ADR-27 §2 |
| [ADR-28](ADR-28-Agent证书体系.md) | Agent 证书：内置两层 CA，私钥不出节点，DB 状态双校验吊销 | Accepted（2026-11-15） | ADR-28 §2 |
| [ADR-29](ADR-29-审计落点.md) | 审计独立库：intent 同步必达、result 幂等补写 | Accepted（2026-11-15） | ADR-29 §2 |
| [ADR-30](ADR-30-镜像拉取方式.md) | Ceph 镜像由 cephadm 直拉，平台不预拉（digest 固定 + 错误码兜底） | Accepted（2026-11-15） | ADR-30 §1 |
| [ADR-31](ADR-31-备份与恢复.md) | 备份数据/密钥/CA/配置，镜像与日志不备；密钥与备份包分离 | Accepted（2026-11-15） | ADR-31 §1 |
| [ADR-32](ADR-32-数据保留与清理.md) | 保留期可配置，审计 180 天硬下限，改动需容量校验 | Accepted（2026-11-15） | ADR-32 §1 |
| [ADR-33](ADR-33-日志与告警链路.md) | 日志由 Agent 直推 VL，告警经 HMAC webhook 回流 | Accepted（2026-11-15） | ADR-33 §1 |
| [ADR-34](ADR-34-会话JWT方案.md) | 会话：JWT + 版本号/黑名单（取代 ADR-26） | Accepted（2026-11-15） | ADR-34 §2 |
| [ADR-35](ADR-35-Agent预装与零SSH.md) | Agent 交付期预装、运行期零 SSH、Server 不碰 Ceph、纳管单位=cluster | Accepted（2026-11-15） | ADR-35 §1 |
| [ADR-36](ADR-36-任务队列去MQ.md) | 取消 RabbitMQ：PG 任务表 + SKIP LOCKED + 租约（取代 ADR-12） | Accepted（2026-11-15） | ADR-36 §2 |
| [ADR-37](ADR-37-容量模型与规模上限.md) | 容量模型与规模上限：单副本 5k 连接、10k 需 3 副本 | Accepted（2026-11-15） | ADR-37 §1 |
| [ADR-38](ADR-38-Agent通信分片.md) | 10 万连接的通信分片：20 片 × 2 对等副本 | **Withdrawn**（改为部署多套实例，保留作参考） | ADR-38 §2 |

> ADR-17 改变了部署的**执行方式**（从手敲命令变成分阶段 playbook），不改任何运行期架构。它同时也是 G6「可重复」与 B1「交付成本可控」的落地手段。

> ADR-07 曾被记为「已决策」而 D1 仍写「待决策」，是一处真实矛盾。2026-11-15 D1 以 **RabbitMQ** 关闭（ADR-12）、D3 以 **自建 Harbor** 关闭（ADR-16），ADR-07 标记为 `Rejected` 保留理由不删。**组件层选型已全部关闭**（最后一项 D7 由 ADR-21 关闭）。2026-11-15 傍晚 D1 再次改判：取消 RabbitMQ（[ADR-36](ADR-36-任务队列去MQ.md)），组件数由 9 类降为 8 类。剩余仅 D2 / D6 / D10 的实现层细节。


### ADR 索引续（ADR-39 ~ ADR-64，2026-11 已确认）

| ADR | 决策 |
| --- | --- |
| ADR-39 | PostgreSQL 单节点 HA 引导态与 1→3 在线扩容 |
| ADR-40 | 单机 PostgreSQL → HA 集群的数据迁移 |
| ADR-41 | 部署 stage 命名对齐软件名 |
| ADR-42 | 单入口部署架构 |
| ADR-43 | 全量逻辑入 role，site.yml 纯薄编排 |
| ADR-44 | 编排逻辑归入软件 role |
| ADR-45 | 配置与密码统一到不入库的 all.yml |
| ADR-46 | 统一 inventory 与 LVS 角色拆分 |
| ADR-47 | 每拓扑独立命名组 |
| ADR-48 | 扁平 inventory 每进程一组 |
| ADR-49 | 组名统一为软件名 |
| ADR-50 | 配置项命名统一为软件名 |
| ADR-51 | etcd 独立入口与 hostvars 修复 |
| ADR-52 | etcd 配置独立于 pg_cluster |
| ADR-53 | 所有 role 配置归位到软件字典 |
| ADR-54 | 禁止 hosts-all，全用显式组 |
| ADR-55 | 允许超融合部署 |
| ADR-56 | 预检不做组校验与组 gating |
| ADR-57 | OS 基线改为可配置白名单 |
| ADR-58 | podman 独立 role |
| ADR-59 | tag / role / inventory 三者同名 |
| ADR-60 | 监控组件配置拆到各自软件字典 |
| ADR-61 | platform 配置块拆分归位 |
| ADR-62 | 剩余 role 变量归位到软件字典 |
| ADR-63 | 恢复 role 自带 defaults 与分层 |
| ADR-64 | 预检全部严格失败即停 |


---

## 15. 实现状态与偏差（2026-12-10）

> 本文 §1~§14 描述的是**目标架构**（含 V1 组件如 LDAP、mTLS CA、task_steps 等）。本节是**当前落地代码**与目标设计的逐项对照，避免把「设计」误读为「已实现」。
> 代码事实以仓库为准；详细审查见 [架构与设计全面审查报告](架构与设计全面审查报告.md) 与 [数据库 DBA 审查与优化方案](数据库DBA审查与优化方案.md)。

### 15.1 已实现（与设计一致）

| 目标设计 | 落地位置 | 状态 |
| --- | --- | --- |
| 控制面 / 数据面分离，平台不代理 IO | `server/` 只操作 PG，无 Ceph/SSH 调用 | ✅ |
| Handler → Service → Store 分层 | `internal/api` 编排，底层包零内部依赖 | ✅ |
| PG 任务表即队列，SKIP LOCKED + 租约 | `internal/task/queue.go` + 三个部分索引 | ✅ |
| 异步工单 `202 + task_id` | POST handler 统一返回 | ✅ |
| 审计独立库 + 两段式 + 链式哈希 | `internal/audit` + 独立连接池；intent fail-closed | ✅ |
| Trace ID 贯通 | 审计生成 → zap 日志 → 错误响应 → 前端可复制展示 | ✅ |
| 结构化日志（zap 后端） | `internal/logging` 用 zapslog 桥接，业务代码仍用 slog API | ✅ |
| 会话 JWT + token_version + refresh 哈希存库 | ADR-34 核心机制 | ✅ |
| HttpOnly + Secure + SameSite Cookie，禁止浏览器本地存储令牌 | `session.go` + 前端 `client.ts`；prod 用 `__Host-` 前缀 + 双提交 CSRF | ✅ 2026-12-10 补齐 |
| 聚合根按 cluster 隔离写操作 | 后端按 body 的 cluster_id 校验；前端有全局集群上下文 | ✅ 前端为单级选择器，region/az 待后端补字段 |
| Agent 拉模式派单接口 | `/v1/agent/tasks/{claim,renew,finish}` + `agent_tokens` 表 | ✅ 2026-12-10 补齐，认证为过渡方案（见 15.2） |

### 15.2 实现与目标的有意偏差

| 目标设计 | 当前实现 | 性质与原因 |
| --- | --- | --- |
| ADR-28：Agent 两层 CA mTLS + 证书链/DB 双校验 | `agent_tokens` 预共享哈希令牌鉴权 | **过渡方案**：完整 PKI 是独立工程；mTLS 落地后在 `requireAgent` 叠加证书校验，接口不变 |
| ADR-34：口令哈希 Argon2id | `bcrypt`（golang.org/x/crypto/bcrypt） | **已知偏离，刻意不改**：存量 bcrypt 哈希无法用 Argon2 验证，强行切换需全员重置密码；留待 V1 账号迁移 |
| ADR-34：jti 黑名单（单会话撤销） | 仅 `token_version`（全员）+ refresh `revoked_at`（单会话） | **部分实现**：当前登出撤销 refresh + 全员 ver 自增已覆盖主要场景；jti 黑名单表未建 |
| §8 数据模型 16 张表 | M0 落地 8 张（业务 6 + 审计 2，含新增 `agent_tokens`） | **分期实施**：`credentials`/`task_steps`/`agent_certs`/`ca_state`/`roles`/`grants` 等属 V1，M0 不做 |
| §5.3 Reconciler 状态对账 | `drift_state` 字段与 `last_sync_at` 已建，无主动对账进程 | **字段先行**：对账逻辑待 V1 |
| §4 技术栈中的 LDAP / OIDC / VictoriaLogs | 仅本地账号 + zap 输出 JSON（可被 VL 采集） | **分期**：LDAP V1；VL 采集与告警链路由部署层落地 |
| §8 `clusters.capability` 含义 | SQL 为 `managed/limited`（纳管模式），前端筛选沿用 | 与设计文档文字一致；需注意与 RBD/RGW/CephFS 那个「能力」维度区分 |

### 15.3 近期架构变更时间线

| 日期 | 变更 | 提交 |
| --- | --- | --- |
| 2026-12-09 | 修 refresh/退出登录 bug；补集群上下文；实测扩展性 | `6f88759` |
| 2026-12-09 | 前端工程框架（useRequest/ErrorBoundary/Toast/Confirm/RequireRole/config） | `5413145` |
| 2026-12-09 | Trace ID 贯通日志与前端；日志换 zap | `7388822` / `29ed4f7` |
| 2026-12-10 | 模块独立性文档；DBA 审查与 0002/0003 迁移 | `3135c0f` / `b278f3f` 等 |
| 2026-12-10 | 修状态值不一致（SUCCEEDED/ok）；动态 SQL 优化；修 UNIQUE NOT VALID 语法 | `afbf9b7` / `d724e28` / `0b4fdeb` |
| 2026-12-10 | 全面审查 + 9 项修复：安全、Cookie 鉴权、派单链路 | `aa0dac7` / `b9372f9` / `a957f16` / `05a0c33` |

### 15.4 真机待验清单

本机无 PostgreSQL 实例，以下需真机验证：

1. 迁移 `0001~0004` 在 PG17 存量快照上回放（含 NOT VALID 与 `agent_tokens` 表）
2. 部署前跑重名检测：`select az_id, name, count(*) from clusters group by az_id, name having count(*) > 1;`
3. Cookie 登录 + CSRF 写操作全流程（prod 下 `__Host-` 前缀需 HTTPS）
4. Agent 派单 → 心跳 → 回报端到端（当前无 Agent 可执行代码，仅有接口）
5. 存量用户需重新登录（本地存储的旧令牌已失效，且这是 ADR-34 要求）
