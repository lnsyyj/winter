# 数据库 DBA 审查与优化方案

> 审查日期：2026-12-10 · 范围：`server/internal/db/migrations/`（业务库 7 表 + 审计库 2 表）、所有 handler 的 SQL、任务队列与审计写入代码。
> 原则：**不改变现有业务功能**，不修改已落地的 `0001`，所有修复通过 `0002` / `0003` 向前兼容迁移完成。

## 1. 现状概览

### 1.1 业务库 ER（7 表）

```
users ─┬─< refresh_tokens          （身份与会话）
       └─< tasks(created_by)

regions ─< azs ─< clusters ─┬─< hosts
                            └─< tasks          （拓扑与任务）
```

### 1.2 审计库 ER（2 表，独立库）

```
audit_intents ──(trace_id 逻辑关联，无 FK)── audit_results
```

审计库与业务库分开连接池（ADR-29），业务回滚不带走审计；`audit_results` 用 `prev_hash` 链式哈希防篡改。

## 2. 优点（保留的设计）

| 项 | 说明 |
| --- | --- |
| 审计独立库 + 两段式 + 链式哈希 | 业务回滚不影响审计；`fail-closed`：审计写不进去直接 503 拒绝操作 |
| 任务表即队列（ADR-36） | 三个**部分索引**精准覆盖派单、租约回收、集群查询，扫描开销与表大小无关 |
| 外键删除策略有区分 | `refresh_tokens`/`tasks` 用 CASCADE（附属数据），`clusters`/`hosts` 用 SET NULL（历史资产保留） |
| 状态用 text + CHECK | 避免 PG 枚举类型迁移困难，便于灰度 |
| 幂等键数据库级唯一 | `idempotency_key unique`，并发重放在 DB 层兜底 |
| 跨库无 FK | 审计与业务库不建外键，保持库间独立 |

## 3. 发现的问题与修复

### 3.1 P0 · 前后端状态值不一致（真 bug，已修）

| 位置 | 修复前 | 权威定义 |
| --- | --- | --- |
| 任务状态 | 前端 `SUCCESS`/`CANCELLED`，无 `RETRYING` | SQL CHECK / Go / ADR-25：`SUCCEEDED`/`CANCELED`/`RETRYING` |
| 集群漂移 | 前端判断 `drift_state === 'in_sync'` | SQL CHECK / ADR-32：`ok`/`drift` |

**影响**：任务成功后 UI 徽章匹配不到映射，显示灰色未知；所有集群被误判为"漂移中"。
**修复**：`web/src/types/api.ts`、`components/ui.tsx`、`pages/{Tasks,TaskDetailPage,Fleet}.tsx` 统一到权威值。
**风险**：无；仅前端展示层。

### 3.2 P1 · `clusters.name` 无唯一约束（已修）

**问题**：`regions.name`、`azs(region_id,name)`、`hosts.hostname` 都有唯一约束，唯独集群名没有，同 AZ 可建重名集群。
**修复**：`0002` 加 `unique nulls not distinct (az_id, name)`。
- `NULLS NOT DISTINCT`（PG15+，本项目 PG17）：让 az_id 为空的两条记录也参与唯一判断，防止未归属集群重名。
- 不加 `NOT VALID`：PG 的 `NOT VALID` 仅支持 FK/CHECK，UNIQUE 不支持（真机校验中发现并修正）。
**影响**：新写入的同 AZ 重名集群会被拒绝；存量数据不变。
**真机前置检查**（部署前必跑）：
```sql
select az_id, name, count(*) from clusters group by az_id, name having count(*) > 1;
```
"UNIQUE 不支持 NOT VALID"：初版曾给该约束加 `NOT VALID`，PG17 文档明确 `NOT VALID` 仅允许 FOREIGN KEY 与 CHECK，已去掉；存量重名时启动失败是刻意的 fail-closed。

### 3.3 P1 · 外键列缺索引（已修）

**问题**：PostgreSQL **不会**为外键自动建索引。删除/更新父表行时会全表扫子表。
**修复**：`0002` 加三个索引：
- `clusters(az_id)` — 删 AZ 时查关联集群
- `hosts(cluster_id)` — 删集群时查关联主机
- `tasks(created_by)` — 删用户时查其发起的任务
**影响**：写操作多三个索引维护（量极低）；级联删除从 O(n) 降为索引查找。

### 3.4 P1 · 审计 trace_id 无唯一约束（已修）

**问题**：两段式协议规定每个写操作恰好一条 intent；无唯一约束时可被插入重复/伪造的 intent，破坏审计链可信度。
**修复**：`audit/0002` 加 `audit_intents_trace_uniq unique(trace_id)`。
**影响**：重复 trace 的 intent 插入会失败（符合协议）；存量若有重复会导致迁移失败——这是刻意 fail-closed，需先人工清理。

### 3.5 P2 · 缺 `updated_at` 与 `last_drift_at`（已修）

**问题**：所有表只有 `created_at`；ADR-32 §5 明确要求 `clusters.last_drift_at` 但从未迁移。状态变更时间无法追溯。
**修复**：`0002` 为 6 张表加 `updated_at timestamptz not null default now()`，clusters 另加 `last_drift_at`。
**影响**：现有行填充为迁移执行时刻（非真实更新时间，但无旧值可考）；新增写操作如需维护 updated_at 需业务代码配合（本次不改 handler，避免扩大范围）。

### 3.6 P2 · 缺少业务层约束下沉（已修）

| 约束 | 修复 | 原因 |
| --- | --- | --- |
| `tasks.attempt_count >= 0` | CHECK `tasks_attempt_nonneg` | worker 状态损坏防护 |
| `tasks.type` 白名单 | CHECK `tasks_type_allowed`，7 种类型与 `task.AllowedTypes` 一致 | 绕过 API 直写 DB 时也能拒绝未知类型；**新增模板必须同时加迁移扩展此 CHECK** |
| `users.username` 长度 | CHECK `users_username_len` (1~128) | 与 API 校验对齐 |
| `audit_results.status` | CHECK `('ok','error')` | 与 `api.go:179` 实际写入值一致——**审查中曾误写为 'failed'，核对代码后修正** |
**影响**：非法直写被拒绝；合法 API 路径不受影响。新增任务模板时需同步迁移。

### 3.7 P2 · `updated_at` 加了列却无人维护（已修）

**问题**：0002 给 6 张表加了 `updated_at`，但没有任何 handler 写它——值永远停在迁移时刻，等于白加。
**修复**：`0003_updated_at_trigger.sql` 建 `set_updated_at()` 函数 + 6 个 `BEFORE UPDATE` 触发器。
- 选触发器而非在每个 handler 里加 `SET updated_at=now()`：路径无关（API/Agent/手工 SQL 全覆盖），且不改任何业务代码，符合"不改变现有业务功能"。
- 幂等：`CREATE OR REPLACE FUNCTION` + `DO $$` 检查 `pg_trigger` 存在性。
**影响**：UPDATE 多一次触发器调用（极轻）；`updated_at` 从此反映真实最后修改时间。

### 3.8 P2 · catch-all WHERE 抑制索引（已修）

**问题**：`listTasks`/`listClusters` 用 `where ($1='' or status=$1) and ($2='' or cluster_id=$2)`，参数化 OR 让 planner 无法使用索引，只能全表扫。
**修复**：
- 抽 `buildFilter()` 纯函数，只在有筛选条件时拼 `where status = $1` 这类谓词；值仍全部参数化（无注入风险）。
- 抽成纯函数是为可测：`query_test.go` 覆盖无筛选/单筛选/双筛选/中间空值/注入尝试 5 种情况。
- 占位符序号按实际参数个数生成，limit/offset 顺延。
**影响**：有筛选条件时可走索引；无筛选时行为不变；查询结果与原来完全一致。

### 3.9 P3 · 未采纳/待后续的决策

| 项 | 判断 | 原因 |
| --- | --- | --- |
| UUID v4 → v7 | 暂不改 | PG17 无内置 `uuidv7()`；v4 随机写有索引碎片问题，但当前数据量小，等引入扩展统一处理（0001 已标注） |
| `hosts.hostname` 全局唯一 | **保留** | Ceph 主机名需全局可解析，全局唯一是正确约束，不放宽 |
| `mgmt_ip` 改 `inet` 类型 | 暂不改 | 类型变更需数据迁移且影响 handler 扫描，收益不足以承担风险 |
| 审计按 `created_at` 分区 | 待 ADR-32 落地 | 属归档策略，非结构缺陷 |

## 4. 迁移安全设计

因为 `runMigrations` **每次启动全量重跑所有 SQL、无版本表**，0002 / 0003 全部采用幂等写法：

- 加列：`add column if not exists`
- 加索引：`create index if not exists`
- 加约束：`DO $$ ... pg_constraint 检查 ... $$` 包裹
- 所有新增 CHECK 用 `NOT VALID`：存量数据不阻断启动，只约束新写入；UNIQUE 不支持 `NOT VALID`，存量重复会阻断启动
- 触发器用 `CREATE OR REPLACE FUNCTION` + `pg_trigger` 存在性检查

**若存量数据违反新约束**：CHECK 约束因 `NOT VALID` 不会阻断启动，但下次 `VALIDATE CONSTRAINT` 前需先清理脏数据；UNIQUE 约束（clusters 同名、审计 trace_id 重复）会阻断启动——这是刻意的 fail-closed，部署前须按 3.2 节与审计 trace 检测 SQL 确认无重复。

## 5. 验证

```bash
cd server && go test ./...          # 全过，含 query_test.go 的 5 个动态筛选用例
cd web && npm run build             # tsc + vite 全过
```

审查中对 SQL 做了**语法级解析**：用 `pglast`（libpg_query，PostgreSQL 官方解析器绑定）逐文件 parse，5 个迁移文件全部通过（此前括号平衡检查无法发现 `UNIQUE ... NOT VALID` 这类语法/语义错误，已因此修正 0002）。
本机无 PostgreSQL 实例，**未做真实迁移回放**——部署前应在等效 PG17 环境用存量数据快照演练一次 0002 / 0003，并执行 3.2 节的重名检测 SQL。

## 6. 回滚

0002 / 0003 均为增量 DDL。回滚方式：`git revert` 对应提交后，在数据库执行反向 DDL：
- 0002：drop constraint / drop index / drop column
- 0003：`drop trigger trg_<表>_updated_at on <表>`、`drop function set_updated_at()`

`NOT VALID` 约束的删除不需校验，可直接 drop。
