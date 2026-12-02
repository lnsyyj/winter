# Ceph 管理平台 · API 与数据模型设计（v0.1 草案）

> **实现状态（2026-12-02 核对）**：本文是**目标态设计**，不是当前代码的镜像。
> `server/` 当前为 M0：仅 9 条 HTTP 路由、JWT 认证、PG 任务表队列、双库两段式审计；
> 本文中的多数 REST 分组、任务步骤表、WebSocket、RBAC 表、Agent 协议、credentials 表均为**规划**，
> 尚未实现。已实现项以 [`server/README.md`](../../../server/README.md) 为准，本文条目会随实现推进逐步勾选。

| 项目 | 内容 |
| --- | --- |
| 文档归属 | 开发工程师（后端，原文第 ③ 岗） |
| 状态 | 草案 · 与 [架构设计](../04-架构师/架构设计-Ceph管理平台.md) §7/§8 对齐 |
| 依据 | [PRD](../../01-产品线/01-产品经理/PRD-Ceph管理平台.md) §5 / §6 |

---

## 1. 接口约定

- 基础路径 `/api/v1`，JSON，UTF-8，时间统一 RFC3339 + UTC，ID 当前用 UUIDv4（`gen_random_uuid()`，PG17 无内置 uuidv7）；UUIDv7 为后续目标。
- 认证：`Authorization: Bearer <JWT>`；Agent 通道使用 mTLS 客户端证书，不复用用户 JWT。
- 幂等：所有 `POST` 变更接口要求 `Idempotency-Key` 头（或服务端按业务参数生成）。
- **变更类接口一律返回 `202 Accepted + {task_id}`，不返回同步结果**；查询类返回 `200`。
- 分页：`?page=&size=`（M0 未实现 sort），统一 `{items, total, page, size}`。
- 错误：`{code, message, trace_id, details}`，业务码与 HTTP 码分离；禁止把 Ceph 原始 stderr 直接返回前端（先脱敏）。
- WebSocket：`/ws/tasks?token=`，推送 `task.step.updated` / `task.status.changed` / `cluster.health.changed` / `agent.status.changed`。

---

## 2. REST 分组

| 资源 | 方法 | 说明 | 返回 |
| --- | --- | --- | --- |
| `/regions` `/azs` | CRUD | 自定义逻辑分组 | 200 |
| `/clusters` | GET / POST | 列表（可按 region/az/健康筛选）；POST = 新建集群任务 | 202 |
| `/clusters/import` | POST | 纳管已有集群（凭据 + 连通性校验） | 202 |
| `/clusters/{id}` | GET / PATCH / DELETE | 详情 / 改元数据 / 解除纳管 | 200 / 202 |
| `/clusters/{id}/sync` | POST | 触发一次状态对账 | 202 |
| `/clusters/{id}/credentials` | PUT | 凭据轮换（只写不读） | 202 |
| `/clusters/{id}/hosts` | GET | 节点与 Agent 状态 | 200 |
| `/clusters/{id}/hosts/precheck` | POST | ansible 前置检查 | 202 |
| `/clusters/{id}/topology` | GET | 拓扑（Host→服务→OSD） | 200 |
| `/clusters/{id}/pools` `/osds` | GET | 资源只读视图 | 200 |
| `/tasks` | GET | 任务列表（多维筛选） | 200 |
| `/tasks/{id}` | GET | 详情 + 步骤 + 日志引用 | 200 |
| `/tasks/{id}/retry` `/cancel` | POST | **人工重跑**（新建任务，`parent_task_id` 指向本任务）/ 取消（仅在安全点生效） | 202 |
| `/task-templates` | GET | 可用白名单任务模板（含参数 schema） | 200 |
| `/tasks` | POST | 提交参数化任务（模板 + 参数 + 目标集群） | 202 |
| `/auth/login` `/auth/logout` | POST | 登录（M0 仅 local；LDAP 规划）/ 登出（撤销当前会话） | 200 / 200 |
| `/auth/sessions` | GET / DELETE | 查看与撤销会话（管理员可踢单会话或踢该用户全部） | 200 / 204 |
| `/users` `/roles` `/grants` | CRUD | RBAC + 三级作用域 | 200 / 202 |
| `/audits` | GET / 导出 | 审计检索与 CSV 导出 | 200 |
| `/alerts` `/alert-rules` | GET / CRUD | 告警事件与规则 | 200 / 202 |
| `/system/components` | GET | 管理面组件健康（区分核心/可降级） | 200 |
| `/system/registry` | GET / PUT | 镜像仓库与离线制品配置 | 200 / 202 |
| `/agent/*` | 内部 | 注册、心跳、任务领取、步骤回报（mTLS，不对外暴露） | — |

---

## 3. 任务状态机

以 [ADR-25](../../02-研发线/04-架构师/ADR-25-任务状态机.md) 为准：**自动重试不动任务号，人工重跑开新单**。

```mermaid
stateDiagram-v2
  [*] --> PENDING: 任务落库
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

步骤级：`PENDING → RUNNING → SUCCEEDED | FAILED | SKIPPED`，其中瞬时错误先进入 `RETRYING`（`attempt_count` 递增），退避到期回到 `RUNNING`。

**与旧版的三处修正**：去掉 `TIMEOUT` 状态（超时用 `last_progress_at` + 告警表示，不新增状态）；删除 `FAILED → PENDING` 回流（人工重跑改开新任务，用 `parent_task_id` 串链）；「集群锁超时」不再等同于取消（那是等待而非取消，记 `last_progress_at`）。

**约束**

- 步骤状态同样有单调递增 `seq`，乱序回报丢弃；
- 步骤字段 `compensable: boolean`，不可逆步骤（`bootstrap`、`osd create`）为 `false`，失败后禁止自动重试；
- 任务与步骤都记录 `started_at / finished_at / retry_count / output_ref`；
- 审计写入失败时任务**拒绝开始**（fail-closed）。

---

## 4. 幂等与并发

| 机制 | 实现 |
| --- | --- |
| 幂等键 | `idempotency_key = sha256(cluster_id + 0x00 + task_type + 0x00 + canonical(params))`，`tasks` 表唯一索引 |
| 集群互斥 | 规划：`pg_advisory_xact_lock(hashtext(cluster_fsid))`（M0 未实现；当前仅 SKIP LOCKED + 租约） |
| 分片并发 | M0：派单用 `SKIP LOCKED` + 租约；集群级 advisory lock 规划中（无独立 MQ，ADR-36） |
| 重复投递 | Agent 本地持久化最近 N 条 `idempotency_key → 结果`，命中直接回报，不重新执行 |
| 前置守卫 | 执行前向 Ceph 查询真实状态，若目标已达期望则直接返回成功（幂等兜底） |
| 死信 | 超过重试上限 → `DEAD_LETTER` 状态（无独立 MQ，无 subject） |

---

## 5. 核心表结构（摘录）

```sql
CREATE TABLE regions (
  id uuid PRIMARY KEY, name text UNIQUE NOT NULL, description text, created_at timestamptz DEFAULT now()
);

CREATE TABLE azs (
  id uuid PRIMARY KEY, region_id uuid NOT NULL REFERENCES regions(id),
  name text NOT NULL, UNIQUE (region_id, name)
);

CREATE TABLE clusters (
  id uuid PRIMARY KEY,
  fsid text UNIQUE NOT NULL,                 -- Ceph FSID，纳管去重依据
  az_id uuid REFERENCES azs(id),
  name text NOT NULL,
  deploy_mode text NOT NULL,                 -- cephadm | rook | manual | unknown
  capability text NOT NULL DEFAULT 'limited', -- managed | limited
  allow_changes boolean NOT NULL DEFAULT false,
  ceph_version text, health text,
  last_sync_at timestamptz, created_at timestamptz DEFAULT now()
);

CREATE TABLE hosts (
  id uuid PRIMARY KEY, cluster_id uuid NOT NULL REFERENCES clusters(id),
  hostname text NOT NULL, mgmt_ip inet, labels jsonb DEFAULT '{}',
  agent_status text, agent_version text, os_version text,
  UNIQUE (cluster_id, hostname)
);

CREATE TABLE credentials (
  id uuid PRIMARY KEY, cluster_id uuid NOT NULL REFERENCES clusters(id),
  type text NOT NULL,                        -- mgr_rest | ceph_conf_keyring | ssh
  cipher_text bytea NOT NULL,                -- 只存密文
  key_id text NOT NULL, rotated_at timestamptz, created_at timestamptz DEFAULT now()
);

CREATE TABLE tasks (
  id uuid PRIMARY KEY, cluster_id uuid REFERENCES clusters(id),
  type text NOT NULL, params jsonb NOT NULL,
  status text NOT NULL,
  idempotency_key text UNIQUE NOT NULL,
  created_by uuid NOT NULL, src_ip inet,
  started_at timestamptz, finished_at timestamptz,
  created_at timestamptz DEFAULT now()
);

CREATE TABLE task_steps (
  id uuid PRIMARY KEY, task_id uuid NOT NULL REFERENCES tasks(id),
  seq int NOT NULL, name text NOT NULL, status text NOT NULL,
  compensable boolean NOT NULL DEFAULT true,
  log_ref text, output jsonb, retry_count int DEFAULT 0,
  UNIQUE (task_id, seq)
);

-- 只追加：撤销 UPDATE/DELETE 权限，按月分区
CREATE TABLE audit_logs (
  id uuid NOT NULL, actor uuid, action text NOT NULL,
  target_type text, target_id uuid, params jsonb,
  src_ip inet, result text, trace_id text,
  before_snapshot jsonb, after_snapshot jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
) PARTITION BY RANGE (created_at);
```

**明确不入库**：指标时序值、日志正文（只存 `log_ref`）、Ceph 完整状态历史大对象。

---

## 6. 任务模板（白名单）示例

```yaml
- type: pool.create
  capability: ceph
  risk: medium
  params:
    name: { type: string, pattern: '^[a-z0-9_-]{1,64}$' }
    pg_num: { type: int, min: 1, max: 32768 }
    size: { type: int, enum: [2, 3] }
  command: ["ceph", "osd", "pool", "create", "{{name}}", "{{pg_num}}", "{{pg_num}}"]
  precheck: "pool not exists"
  compensable: false

- type: host.precheck
  capability: system
  risk: low
  params:
    hosts: { type: array, items: uuid }
  command: ["ansible-playbook", "precheck.yml", "--limit", "{{hosts}}"]
  compensable: true
```

**执行规约**：命令以 `exec argv` 方式执行（不经过 shell），参数先按 schema 强类型校验再填入；禁止 `bash -c`、禁止模板中出现用户输入拼接的 shell 元字符。模板变更走代码评审 + 版本化发布。

---

## 7. Agent 内部协议（要点）

| 消息 | 方向 | 内容 |
| --- | --- | --- |
| `Register` | A→S | 节点 ID、证书指纹、能力集、Agent 版本、OS/podman 版本 |
| `Heartbeat` | A→S | 10s，负载、能力状态 |
| `FetchTask` / `TaskAssign` | A↔S | 按能力集与集群分片领取任务 |
| `StepReport` | A→S | `task_id, seq, status, log_chunk, output, duration` |
| `TaskSignature` | S→A | 任务签名 + nonce + 过期时间，Agent 验签后才执行 |

---

## 8. 待补 / 待确认

- OpenAPI 3.1 规范文件与自动生成的 SDK；
- 错误码字典、限流策略、审计导出字段白名单；
- `deploy_mode` 与 Ceph 版本的**能力矩阵**（决定哪些任务模板对哪些集群可用，对应 PRD FR-01）；
- 队列已落地为 PG `tasks` 表（ADR-36），无独立 MQ，无需 subject 设计。
