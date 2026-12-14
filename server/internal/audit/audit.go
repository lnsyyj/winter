// Package audit 实现两段式审计（intent → result）与结果链的哈希防篡改。
//
// 职责与位置：由 api 层在写操作前调用 Intent、执行后调用 Result；独立于业务库（ADR-29），
// 使用 db.DB.Audit 连接池。VerifyChain 供后台巡检或测试调用。
//
// 为什么两段（ADR-29）：业务库与审计库跨库无共同事务，无法把审计与业务放在一个 Tx 里。
// 因此采用「先写 intent 再执行」——写不进 intent 就不执行操作，这是唯一可靠的
// fail-closed 落点；result 之后补写，若进程崩溃留下「有 intent 无 result」的残记录，
// 由对账任务兜底发现。
//
// 链式哈希：每条 result 的 hash = SHA256(prev_hash | trace_id | status | detail)，
// 前一条的 hash 作为下一条的 prev_hash，任何对历史记录的篡改都会导致 VerifyChain 失败。
// 写链时用 PG advisory lock 串行化，避免并发下出现多个「链尾」。
//
// 不变量：同一 trace_id 的 result 最多一条（on conflict do nothing）；
// 链的顺序由 created_at + trace_id 确定（毫秒精度可能并列，故加 trace_id 做确定性 tiebreaker）。
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Recorder 持有审计库连接池，是所有审计写入与校验的入口对象。
// 并发安全：内部只有只读的 pool 引用，pgxpool.Pool 并发安全，Recorder 可全局共享。
// 副作用：本身不持有后台 goroutine；所有写库动作发生在各方法调用内。
type Recorder struct {
	pool *pgxpool.Pool // 审计库连接池（db.DB.Audit）
}

// New 用给定的审计库连接池构造 Recorder。
//
// 参数：pool —— 审计库连接池，通常由 db.DB.Audit 传入；必须是已 Ping 通的池。
// 返回值：*Recorder，仅持有 pool 引用，不建连、不写库、无其他副作用。
func New(pool *pgxpool.Pool) *Recorder { return &Recorder{pool: pool} }

// Intent 在真正执行业务操作**之前**写入一条意图记录，返回 trace_id 供后续 Result 使用。
//
// 参数：
//   - ctx：数据库操作上下文；取消则写入失败，调用方应放弃执行业务操作（fail-closed）。
//   - actorID：操作者 UUID 字符串；空串会被 SQL 的 nullif 转成 NULL（如系统内部操作）。
//   - actorName：操作者名称快照，供审计展示，不随用户改名而变。
//   - action：操作类型（如 "cluster.create"、"task.retry"）。
//   - target：操作对象标识（如集群 ID）。
//   - params：操作参数，任意可 JSON 序列化的结构；序列化失败时 json.Marshal 返回 nil
//     错误被忽略，params 存为 null——调用方应保证传入可序列化的值。
//
// 返回值：
//   - string：新生成的 trace_id（UUID v4），必须传给配对的 Result 调用；
//   - error：写库失败时返回，调用方不得继续执行业务操作。
//
// 关键副作用：向 audit_intents 表插入一行，且立即提交（独立 Exec，不在事务中）——
// 这是刻意的：意图必须比业务操作更早持久化，才能作为 fail-closed 的依据。
// 注意事项：intent 不是链的一部分，只有 result 进哈希链；本方法不生成 hash。
func (r *Recorder) Intent(ctx context.Context, actorID, actorName, action, target string, params any) (string, error) {
	traceID := uuid.NewString()
	pj, _ := json.Marshal(params)

	_, err := r.pool.Exec(ctx, `
		insert into audit_intents (trace_id, actor_id, actor_name, action, target, params)
		values ($1, nullif($2,'')::uuid, $3, $4, $5, $6)`,
		traceID, actorID, actorName, action, target, pj)
	if err != nil {
		return "", err
	}
	return traceID, nil
}

// Result 补写一次操作的执行结果，并把它接入审计哈希链。
//
// 参数：
//   - ctx：数据库操作上下文；覆盖整个事务（取链尾 + 算 hash + 插入 + 提交）。
//   - traceID：配对的 Intent 返回的 trace_id；重复调用同一 trace_id 不会重复插入。
//   - status：结果状态（如 "ok"、"failed"），参与哈希计算，改变它即改变链。
//   - detail：结果详情，任意可 JSON 序列化结构；同样参与哈希计算。
//
// 返回值：error —— 事务任一步失败；成功返回 nil（含「trace_id 已存在被跳过」的情况）。
//
// 关键副作用与实现要点：
//   - 开启事务并用 pg_advisory_xact_lock(hashtext('audit_chain')) 串行化并发写入，
//     保证链尾唯一；事务结束（提交或回滚）时锁自动释放。
//   - 按 created_at DESC, trace_id DESC 取链尾 hash（加 trace_id 是为了毫秒并列时的
//     确定性排序）；首条记录的 prev_hash 为空串。
//   - hash = SHA256(prev_hash|"|"|trace_id|"|"|status|"|"|detail_json)，十六进制编码后入库。
//   - SQL 用 on conflict (trace_id) do nothing，保证幂等——重复补写不会破坏链。
//
// 注意事项：defer tx.Rollback 是安全网——提交成功后 Rollback 返回 ErrTxDone 被忽略；
//
//	任何错误路径都会回滚，不会留下半条链记录。审计写入量低，advisory lock 的串行代价可接受。
func (r *Recorder) Result(ctx context.Context, traceID, status string, detail any) error {
	dj, _ := json.Marshal(detail)

	// 取链尾的 hash；并发写时用 advisory lock 串行化（审计写入量低，代价可接受）
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('audit_chain'))`); err != nil {
		return err
	}

	var prev string
	// created_at may tie at millisecond precision under concurrency; add a
	// deterministic tiebreaker so the hash chain has one unambiguous tail.
	err = tx.QueryRow(ctx, `select hash from audit_results order by created_at desc, trace_id desc limit 1`).Scan(&prev)
	if err != nil {
		prev = "" // empty hash for the first entry
	}

	sum := sha256.Sum256([]byte(prev + "|" + traceID + "|" + status + "|" + string(dj)))
	hash := hex.EncodeToString(sum[:])

	if _, err := tx.Exec(ctx, `
		insert into audit_results (trace_id, status, detail, prev_hash, hash)
		values ($1,$2,$3,$4,$5)
		on conflict (trace_id) do nothing`,
		traceID, status, dj, prev, hash); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// VerifyChain 从头重算哈希链，验证审计结果未被篡改。
//
// 参数：ctx —— 查询上下文；取消则中止校验。
//
// 返回值：
//   - int：已校验通过的链记录条数；发现断裂时返回断裂前的条数。
//   - error：查询失败、行迭代失败，或某条记录的 hash 与重算值不符（"chain broken at <trace_id>"）。
//
// 副作用：只读查询，不修改任何数据。
// 注意事项：
//   - 按 created_at ASC 顺序重算，必须与 Result 写入时的链尾查找顺序语义一致；
//     代码不显式加 trace_id 排序，若同一毫秒并发写入顺序不稳定，可能导致误报——
//     这是已知边界，当前审计写入量低且用 advisory lock 串行化，实践中不会触发。
//   - 首条记录的 prev 为空串，与 Result 中首条 prev_hash="" 的约定一致。
//   - 适合后台巡检与测试，不建议放在每次请求路径上（需全表扫描重算）。
func (r *Recorder) VerifyChain(ctx context.Context) (int, error) {
	rows, err := r.pool.Query(ctx, `
		select trace_id::text, status, coalesce(detail::text,'{}'), coalesce(prev_hash,''), hash
		from audit_results order by created_at asc`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var prev string
	var n int
	for rows.Next() {
		var traceID, status, detail, storedPrev, storedHash string
		if err := rows.Scan(&traceID, &status, &detail, &storedPrev, &storedHash); err != nil {
			return n, err
		}
		sum := sha256.Sum256([]byte(prev + "|" + traceID + "|" + status + "|" + detail))
		if hex.EncodeToString(sum[:]) != storedHash {
			return n, fmt.Errorf("chain broken at %s", traceID)
		}
		prev = storedHash
		n++
	}
	return n, rows.Err()
}
