// Package task 实现 ADR-36「任务表即队列」的服务端语义。
//
// 职责与位置：本包把 PostgreSQL 的 tasks 表当作队列使用（无独立 MQ），提供派单（Claim）、
// 租约回收（ReclaimExpired）、心跳续租（Renew）、终态写入（Finish）与统计（Stats）。
// 由 api 层的 Agent handler 调用；Agent 执行体本身不在此包内（本期无执行体）。
//
// 并发模型：多副本 Server 可同时派单，靠 PostgreSQL 的 `for update skip locked`
// 保证同一行只被一个 Claim 取走；无需应用层分布式锁。
// 不变量：状态机 PENDING/RETRYING → RUNNING → SUCCEEDED/FAILED/CANCELED/DEAD_LETTER；
//
//	ReclaimExpired 只能把 RUNNING 且租约过期的任务改为 RETRYING 或 DEAD_LETTER。
package task

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// Defaults match the ADR-36 values. Kept for callers that do not supply a
	// Policy and for table-driven tests of the backoff strategy.
	DefaultLease = 30 * time.Second
	MaxAttempts  = 5
)

// defaultBackoffs is the ADR-36 retry sequence: 1s → 5s → 30s → 2min → 10min.
// backoffSteps is kept as an alias for existing tests.
var backoffSteps = []time.Duration{
	1 * time.Second,
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
}

// Policy 承载从 config 层传入的队列策略参数（ADR-36）。
//
// 参数含义与影响：
//   - Lease：派单租约窗口；Agent 必须在此时间内心跳续租，否则任务被 ReclaimExpired 回收。
//   - MaxTries：最大尝试次数；attempt_count 达到该值即进 DEAD_LETTER，不再自动重投。
//   - Backoffs：逐次重试的退避序列（秒级语义由切片元素决定），第 N 次失败取第 N 项。
//
// 所有权：切片 Backoffs 由 config.Load 构造后传入，本包只读、不修改其内容。
// 副作用：无——纯数据容器。
type Policy struct {
	Lease    time.Duration
	MaxTries int
	Backoffs []time.Duration
}

// DefaultPolicy 返回与 ADR-36 一致的默认策略（租约 30s、最多 5 次、
// 退避 1s/5s/30s/2m/10m），供不传配置的调用方与单测使用。
// 副作用：返回的 Backoffs 直接引用包级 backoffSteps 切片，调用方不应修改。
func DefaultPolicy() Policy {
	return Policy{Lease: DefaultLease, MaxTries: MaxAttempts, Backoffs: backoffSteps}
}

// BackoffDelay 用**默认策略**返回第 attempt 次失败后应等待的时长，保留为导出函数
// 供既有单测使用；运行时代码应走 Queue.policy 对应的 delayFor，以支持配置覆盖。
//
// 参数：attempt —— 已失败的尝试次数，1-based；< 1 按 1 处理，超出序列长度取最后一项。
// 返回值：退避时长；序列为空时返回 0（默认策略下不会发生）。
// 副作用：无——纯函数。
func BackoffDelay(attempt int) time.Duration {
	return delayFor(backoffSteps, attempt)
}

// delayFor 按 1-based 的 attempt 从退避序列中取对应时长。
//
// 参数：
//   - steps：退避序列，按尝试顺序排列；必须按升序号使用，本函数不检查单调性。
//   - attempt：失败次数；< 1 归一到 1，> len(steps) 时复用最后一项（封顶语义）。
//
// 返回值：对应退避时长；steps 为空时返回 0，调用方需保证序列非空（config.Load 已校验）。
// 副作用：无——纯函数，不修改 steps。
func delayFor(steps []time.Duration, attempt int) time.Duration {
	if len(steps) == 0 {
		return 0
	}
	if attempt < 1 {
		attempt = 1
	}
	if attempt > len(steps) {
		return steps[len(steps)-1]
	}
	return steps[attempt-1]
}

// Queue 封装 tasks 表上的全部队列操作，持有连接池与策略。
// 并发安全：仅持有只读的 pool 与 policy 引用，可被多个 goroutine 共享；无需额外加锁，
//
//	串行化由数据库的 `for update skip locked` 与 advisory lock 完成。
//
// 副作用：本结构体不持有后台 goroutine；所有写库动作发生在方法调用内。
type Queue struct {
	pool   *pgxpool.Pool // 业务库连接池（tasks 表所在库）
	policy Policy        // 经 config 校验的队列策略，只读
}

// New 用 ADR-36 默认策略构造 Queue，保持旧调用方签名不变。
// 参数：pool —— 业务库连接池。返回值：*Queue。副作用：无——仅赋值，不建连、不写库。
func New(pool *pgxpool.Pool) *Queue { return NewWithPolicy(pool, DefaultPolicy()) }

// NewWithPolicy 用指定策略构造 Queue，供 config 层参数（租约/重试/退避）注入。
//
// 参数：
//   - pool：业务库连接池，必须已 Ping 通。
//   - p：队列策略；调用方（config.Load）应已校验 Lease>0、MaxTries>=1、Backoffs 非空。
//
// 返回值：*Queue。副作用：无——仅保存引用，不复制切片、不写库。
func NewWithPolicy(pool *pgxpool.Pool, p Policy) *Queue { return &Queue{pool: pool, policy: p} }

// ClaimedTask 是 Claim 的派单结果，交给 api 层序列化下发给 Agent。
//
// 字段来源均为 Claim 中 SQL 的 RETURNING 子句：
//   - ID：任务 UUID 字符串。
//   - Type：任务类型（须在 AllowedTypes 中，见 template.go）。
//   - ClusterID：目标集群 UUID 字符串；无集群的任务为空串。
//   - Params：任务参数的原始 JSON 字节；直接透传，不在本包解析。
//   - AttemptCount：当前已尝试次数（Claim 时不含本次，首次为 0）。
//   - IdempotencyKey：幂等键；Agent 执行时需用它避免重复副作用。
//
// 副作用：无——纯数据载体。
type ClaimedTask struct {
	ID             string
	Type           string
	ClusterID      string
	Params         []byte
	AttemptCount   int
	IdempotencyKey string
}

// Claim 领取一条可执行任务。
//
// 两个硬要求（ADR-36 §4）都在这里：
//   - SKIP LOCKED：多副本 Server 并发派单时各拿各的行，互不阻塞；
//   - 选取与状态迁移在同一个事务、同一条语句里完成：不可能出现
//     「派单成功但状态还是 PENDING」导致重复派发。
//
// 队列空返回 (nil, nil)，不是错误；调用方据此退避轮询。
//
// 参数：
//   - ctx：事务上下文；取消则派单失败。
//   - owner：领取者标识（Agent node_id），不得为空——空 owner 会导致租约无人认领。
//   - lease：本次派单的租约时长；<= 0 时回退到 q.policy.Lease（配置值）。
//
// 返回值：
//   - *ClaimedTask：领到的任务；队列空（无 PENDING/RETRYING 且到期的行）时为 nil。
//   - error：owner 为空、事务失败、SQL 执行失败或提交失败。
//
// 关键副作用：把选中行 status 从 PENDING/RETRYING 改为 RUNNING，设置 lease_owner、
// leased_until=now()+lease、started_at（首次）、last_progress_at=now()；事务提交后生效。
// 并发安全：`for update skip locked` 让多副本各取各的行，不阻塞、不重复派发。
// 注意事项：选取与状态迁移在同一条 CTE+UPDATE 语句里完成，保证「派单成功」与
//
//	「状态已变」原子一致；defer tx.Rollback 是错误路径的安全网。
func (q *Queue) Claim(ctx context.Context, owner string, lease time.Duration) (*ClaimedTask, error) {
	if owner == "" {
		return nil, fmt.Errorf("claim owner must not be empty (Agent node_id required)")
	}
	if lease <= 0 {
		lease = q.policy.Lease
	}

	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("start claim transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var t ClaimedTask
	err = tx.QueryRow(ctx, `
		with picked as (
			select id
			  from tasks
			 where status in ('PENDING', 'RETRYING')
			   and next_retry_at <= now()
			 order by next_retry_at, created_at
			   for update skip locked
			 limit 1
		)
		update tasks t
		   set status            = 'RUNNING',
		       lease_owner       = $1,
		       leased_until      = now() + make_interval(secs => $2::double precision),
		       started_at        = coalesce(t.started_at, now()),
		       last_progress_at  = now()
		  from picked p
		 where t.id = p.id
		returning t.id::text, t.type, coalesce(t.cluster_id::text, ''),
		          t.params::text, t.attempt_count, coalesce(t.idempotency_key, '')`,
		owner, lease.Seconds()).Scan(
		&t.ID, &t.Type, &t.ClusterID, &t.Params, &t.AttemptCount, &t.IdempotencyKey)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim task: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit claim: %w", err)
	}
	return &t, nil
}

// ReclaimExpired 回收租约过期的 RUNNING 任务，返回实际回收条数。
//
// 退避与死信判定放在 Go 侧逐行做，只保留一份策略（delayFor），
// 避免 SQL 里再抄一遍序列导致两边漂移。每行都带 status='RUNNING' 条件，
// 保证与刚刚完成/续租的任务并发时不会把终态改回去。
//
// 参数：ctx —— 事务上下文；覆盖「扫描 → 逐行判定 → 更新 → 提交」全过程。
// 返回值：
//   - int：实际回收的行数；无过期任务时返回 0（非错误）。
//   - error：事务失败、扫描/更新失败或提交失败。
//
// 关键副作用：对每个过期任务——
//   - attempt_count + 1；
//   - nextAttempt >= MaxTries 时置 status=DEAD_LETTER，否则 RETRYING 且
//     next_retry_at=now()+对应退避；
//   - 清空 leased_until/lease_owner，写 error_code='LEASE_EXPIRED'。
//
// 并发安全：候选行用 `for update skip locked` 锁定；更新时再次带 status='RUNNING' 条件，
//
//	即便期间有 Agent 完成/续租也不会被改回，防止「僵尸任务复活」。
//
// 注意事项：用 advisory lock 不适用此处（无需串行化判定），仅事务+行锁即可；
//
//	退避时长来自 q.policy.Backoffs（配置值），与 Claim 的策略保持一致。
func (q *Queue) ReclaimExpired(ctx context.Context) (int, error) {
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("start reclaim transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		select id::text, attempt_count
		  from tasks
		 where status = 'RUNNING' and leased_until < now()
		 order by leased_until
		   for update skip locked`)
	if err != nil {
		return 0, fmt.Errorf("scan expired leases: %w", err)
	}
	type expired struct {
		id      string
		attempt int
	}
	var candidates []expired
	for rows.Next() {
		var e expired
		if err := rows.Scan(&e.id, &e.attempt); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan expired task row: %w", err)
		}
		candidates = append(candidates, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("iterate expired tasks: %w", err)
	}
	rows.Close()

	reclaimed := 0
	for _, e := range candidates {
		nextAttempt := e.attempt + 1
		status := "RETRYING"
		if nextAttempt >= q.policy.MaxTries {
			status = "DEAD_LETTER"
		}
		_, err := tx.Exec(ctx, `
			update tasks
			   set attempt_count    = $2,
			       status           = $3,
			       next_retry_at    = now() + make_interval(secs => $4::double precision),
			       leased_until     = null,
			       lease_owner      = null,
			       error_code       = 'LEASE_EXPIRED',
			       last_progress_at = now()
			 where id = $1::uuid and status = 'RUNNING'`,
			e.id, nextAttempt, status, delayFor(q.policy.Backoffs, nextAttempt).Seconds())
		if err != nil {
			return 0, fmt.Errorf("reclaim task %s: %w", e.id, err)
		}
		reclaimed++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit reclaim: %w", err)
	}
	return reclaimed, nil
}

// Renew 由 Agent 心跳调用，延长自己名下 RUNNING 任务的租约。
//
// 参数：
//   - ctx：数据库操作上下文。
//   - taskID：任务 UUID 字符串。
//   - owner：领取者标识；必须与 Claim 时一致，否则更新 0 行。
//   - lease：续租时长；<= 0 时回退到 q.policy.Lease。
//
// 返回值：
//   - bool：true 表示续租成功；false 表示任务已不在该 owner 名下（已被回收或已完成），
//     调用方应停止执行该任务，避免产生无人认领的副作用。
//   - error：SQL 执行失败。
//
// 关键副作用：成功时把 leased_until 延到 now()+lease、last_progress_at 刷新为 now()。
// 并发安全：WHERE 同时约束 id、lease_owner 与 status='RUNNING'，天然防止旧 Agent
//
//	的迟到心跳续到已被新 owner 领取的任务上。
//
// 注意事项：本函数不使用事务（单条 UPDATE 原子完成），性能开销低，适合高频心跳。
func (q *Queue) Renew(ctx context.Context, taskID, owner string, lease time.Duration) (bool, error) {
	if lease <= 0 {
		lease = q.policy.Lease
	}
	tag, err := q.pool.Exec(ctx, `
		update tasks
		   set leased_until = now() + make_interval(secs => $3::double precision),
		       last_progress_at = now()
		 where id = $1::uuid and lease_owner = $2 and status = 'RUNNING'`,
		taskID, owner, lease.Seconds())
	if err != nil {
		return false, fmt.Errorf("renew task %s: %w", taskID, err)
	}
	return tag.RowsAffected() == 1, nil
}

// Finish 把任务推到终态，并清除租约信息。
//
// 参数：
//   - ctx：数据库操作上下文。
//   - taskID：任务 UUID 字符串。
//   - owner：领取者标识；不匹配或任务已非 RUNNING 时更新 0 行（拒绝写入）。
//   - status：终态，只允许 SUCCEEDED / FAILED / CANCELED / DEAD_LETTER；
//     其他值直接返回错误，不触碰数据库。
//   - errCode：错误码；空串被 SQL 的 nullif 转为 NULL。
//   - errMessage：错误详情；空串同样转为 NULL。
//
// 返回值：
//   - bool：true 表示状态写入成功；false 表示 owner 不匹配或任务已不在 RUNNING
//     （已被回收/完成），调用方不应据此认为操作失败重试。
//   - error：非法 status 或 SQL 执行失败。
//
// 关键副作用：status 改为指定终态，finished_at=now()，清空 leased_until，
//
//	写 error_code/error_message，刷新 last_progress_at。
//
// 并发安全：WHERE 带 id + lease_owner + status='RUNNING' 三重条件，防止旧 Agent
//
//	的迟到回报覆盖新租约任务。
//
// 注意事项：本函数不使用事务（单条 UPDATE 原子完成）；「owner 不匹配」返回 false
//
//	而非 error，是刻意的——这是正常的并发竞争结果，不是系统故障。
func (q *Queue) Finish(ctx context.Context, taskID, owner, status, errCode, errMessage string) (bool, error) {
	switch status {
	case "SUCCEEDED", "FAILED", "CANCELED", "DEAD_LETTER":
	default:
		return false, fmt.Errorf("invalid terminal status %q", status)
	}
	tag, err := q.pool.Exec(ctx, `
		update tasks
		   set status           = $3,
		       finished_at      = now(),
		       error_code       = nullif($4, ''),
		       error_message    = nullif($5, ''),
		       leased_until     = null,
		       last_progress_at = now()
		 where id = $1::uuid and lease_owner = $2 and status = 'RUNNING'`,
		taskID, owner, status, errCode, errMessage)
	if err != nil {
		return false, fmt.Errorf("finish task %s: %w", taskID, err)
	}
	return tag.RowsAffected() == 1, nil
}

// QueueStats 是队列深度快照，供「队列深度可观测」验收（TC-40）与运维看板使用。
//
// 字段含义：
//   - Pending：PENDING + RETRYING 的任务数（待执行队列深度）。
//   - OldestSecs：最早待执行任务的等待秒数；无待执行任务时为 0。
//   - Running：RUNNING 任务数（正在执行）。
//   - DeadLetter：DEAD_LETTER 任务数（进死信、不再自动重投）。
type QueueStats struct {
	Pending    int     `json:"pending"`
	OldestSecs float64 `json:"oldest_age_seconds"`
	Running    int     `json:"running"`
	DeadLetter int     `json:"dead_letter"`
}

// Stats 用一次聚合查询返回队列深度快照。
//
// 参数：ctx —— 查询上下文。
// 返回值：QueueStats（各字段含义见类型注释）与 error（查询失败时 stats 为零值）。
//
// 实现说明：用一次扫描 + CASE 聚合，而不是把 FILTER 挂在 extract()/非聚合表达式上——
//
//	SQL 的 FILTER 只能紧跟聚合函数调用，挂在 extract(...) 后会直接语法错误。
//
// 副作用：只读查询，不修改 tasks 表。
// 注意事项：全表聚合，任务量大时会变慢；仅用于看板/验收轮询，不放高频路径。
func (q *Queue) Stats(ctx context.Context) (QueueStats, error) {
	var s QueueStats
	// 用一次扫描 + CASE，而不是把 FILTER 挂在 extract()/非聚合表达式上：
	// FILTER 只能紧跟聚合函数调用，挂在 extract(...) 后会直接语法错误。
	err := q.pool.QueryRow(ctx, `
		select
			coalesce(sum(case when status in ('PENDING', 'RETRYING') then 1 else 0 end), 0),
			coalesce(extract(epoch from now() - min(
				case when status in ('PENDING', 'RETRYING') then created_at end)), 0),
			coalesce(sum(case when status = 'RUNNING' then 1 else 0 end), 0),
			coalesce(sum(case when status = 'DEAD_LETTER' then 1 else 0 end), 0)
		  from tasks`).Scan(&s.Pending, &s.OldestSecs, &s.Running, &s.DeadLetter)
	if err != nil {
		return s, fmt.Errorf("query queue stats: %w", err)
	}
	return s, nil
}
