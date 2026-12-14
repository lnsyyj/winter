// Package db 负责数据库连接池与 schema 迁移。
//
// 职责与位置：本包位于启动链「配置 → 连接池 → Ping → 迁移 → 管理员 → 监听」的第二、三步，
// 由 server/main.go 调用；下游 api、audit、task、auth 都从 *DB 取池使用。
//
// 两个池：业务库 Pool 与审计库 Audit（ADR-29 要求审计独立库）。M0 允许两者指向同一实例
// （由 config 的 AUDIT_DATABASE_URL 缺省回退到 DATABASE_URL 实现），但代码里始终维护
// 两个 *pgxpool.Pool，将来拆库时调用方无需改动——这是刻意保持的不变量。
//
// 不变量与边界：
//   - Open 成功后两个池必定非 nil 且已 Ping 通过；失败时已建好的池会被关闭，不留泄漏。
//   - Migrate 幂等（迁移 SQL 全是 create ... if not exists），可重复执行。
//   - 迁移 SQL 通过 go:embed 编进二进制，现场无需分发 SQL 文件（ADR-14）。
package db

import (
	"context"
	"embed"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// businessMigrations 是业务库迁移 SQL 的嵌入文件系统，包含 migrations/*.sql。
// go:embed 指令把目录内容编进二进制；runMigrations 按文件名字典序执行。
// 副作用：编译期只读目录内容，运行时只读，无外部依赖。
//
//go:embed migrations/*.sql
var businessMigrations embed.FS

// auditMigrations 是审计库迁移 SQL 的嵌入文件系统，包含 migrations/audit/*.sql。
// 与业务迁移分开存放，保证 ADR-29 的审计库独立演进；执行时同样按文件名字典序。
//
//go:embed migrations/audit/*.sql
var auditMigrations embed.FS

// DB 持有业务库与审计库两个连接池，是启动成功后唯一的数据库句柄容器。
//
// 生命周期：由 Open 创建、由调用方 defer Close 释放；不可在 Close 后继续使用。
// 并发安全：pgxpool.Pool 本身并发安全，DB 可被多个 goroutine 共享读取，无需额外加锁。
// 副作用：本结构体不持有后台 goroutine；连接的建立与回收由 pgxpool 内部管理。
type DB struct {
	// Pool 是业务库连接池，供集群、任务、会话等常规读写使用（tasks 表即队列，ADR-36）。
	Pool *pgxpool.Pool
	// Audit 是审计库连接池，供 audit.Recorder 写入 intent/result 两段式审计记录。
	// M0 下可能与 Pool 指向同一实例，但始终是两个独立池对象。
	Audit *pgxpool.Pool
}

// PoolConfig 承载从 config 层传来的连接池参数（ADR-37）。
//
// 设计取舍：参数类型定义在 db 包而非直接接收 *config.Config，是为了避免
// db → config 的包依赖环；调用方（server/main.go）负责把 Config 字段映射过来。
//
// 参数含义与影响：
//   - MaxConns：每池最大连接数；越大并发查询能力越强，但占更多 PG 服务端连接。
//   - MinConns：最小保底连接数；大于 0 时池初始化即建连，避免冷启动延迟。
//   - MaxConnLifetime：单连接最长存活时间，到期轮换，防止长连接累积状态。
//   - MaxConnIdleTime：空闲连接回收时间，低于此值的空闲连接被关闭以省资源。
//
// 取值范围与合法性由 config.Load 校验（MaxConns >= 1 且 <= int32 上限、
// 0 <= MinConns <= MaxConns、时长可解析），本包不重复校验。
type PoolConfig struct {
	MaxConns        int
	MinConns        int
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

// Open 依次建立业务库与审计库连接池，并对两者做 Ping 健康检查。
//
// 参数：
//   - ctx：用于建连与 Ping 的上下文；传入已取消的 ctx 会导致启动失败（fail-fast）。
//   - businessURL：业务库 DSN（含已 URL 编码的口令）。
//   - auditURL：审计库 DSN；M0 下可与 businessURL 相同。
//   - pc：连接池参数，由 config.Load 校验后传入。
//
// 返回值：
//   - *DB：两个池均已就绪；调用方必须 defer Close。
//   - error：任一池建连或 Ping 失败；错误信息标明是业务库还是审计库。
//
// 关键副作用与注意事项：
//   - 建立真实 TCP 连接与外部数据库交互；失败路径会关闭已成功建立的第一个池，
//     不泄漏连接资源。
//   - 不执行迁移——迁移由后续的 Migrate 单独负责，保证步骤清晰、错误可定位。
func Open(ctx context.Context, businessURL, auditURL string, pc PoolConfig) (*DB, error) {
	bp, err := openPool(ctx, businessURL, pc)
	if err != nil {
		return nil, fmt.Errorf("connect business database: %w", err)
	}
	ap, err := openPool(ctx, auditURL, pc)
	if err != nil {
		bp.Close()
		return nil, fmt.Errorf("connect audit database: %w", err)
	}
	return &DB{Pool: bp, Audit: ap}, nil
}

// openPool 按给定 DSN 与参数创建单个 pgxpool 连接池并 Ping 验证。
//
// 参数：
//   - ctx：建连与 Ping 的上下文；Ping 额外套 5s 超时，防止数据库不可达时长时间挂起。
//   - dsn：PostgreSQL 连接串；pgxpool.ParseConfig 负责解析（口令中的特殊字符需 URL 编码）。
//   - pc：池容量与生命周期参数，直接赋给 pgxpool.Config。
//
// 返回值：
//   - *pgxpool.Pool：已 Ping 通的池；
//   - error：DSN 非法、建连失败或 Ping 超时。失败时内部已关闭池，调用方无需 cleanup。
//
// 副作用：创建到数据库的连接与外部资源；失败时关闭半建的池。
// 注意事项：MaxConns 在 config 层校验为 <= int32 上限，这里转为 int32 赋给 pgxpool；
//
//	若绕过 config 直接用超大值调用，转换会溢出——本函数假定入参已校验。
func openPool(ctx context.Context, dsn string, pc PoolConfig) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = int32(pc.MaxConns)
	cfg.MinConns = int32(pc.MinConns)
	cfg.MaxConnLifetime = pc.MaxConnLifetime
	cfg.MaxConnIdleTime = pc.MaxConnIdleTime

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// Close 释放业务库与审计库两个连接池。
//
// 参数：无（方法接收者 d 为 *DB）。
// 返回值：无；关闭失败不返回错误，由 pgxpool 内部处理。
//
// 关键副作用：关闭所有底层连接，之后使用 d.Pool / d.Audit 会失败——因此调用方
// 必须保证 Close 后不再访问它们（通常 defer 在 main 返回路径上）。
// 注意事项：当两个池指向同一实例时仍是两个独立对象，必须各关一次；
//
//	代码用 d.Audit != d.Pool 判重，避免理论上重复关闭同一对象（防御性编程）。
func (d *DB) Close() {
	if d.Pool != nil {
		d.Pool.Close()
	}
	if d.Audit != nil && d.Audit != d.Pool {
		d.Audit.Close()
	}
}

// Migrate 按文件名顺序执行嵌入的 SQL（幂等：全部 create ... if not exists）
// Migrate 按文件名顺序对业务库与审计库执行嵌入的迁移 SQL。
//
// 参数：ctx —— 迁移执行的上下文；取消时 DDL 会中断，启动随之失败。
// 返回值：error —— 任一库任一迁移文件执行失败；错误信息标明业务库还是审计库及文件名。
//
// 关键副作用：修改数据库 schema（建表/建索引）。迁移 SQL 全部是
//
//	create ... if not exists，因此本方法幂等，可安全重复执行（重启、多副本同时启动）。
//
// 注意事项：业务库先于审计库迁移；两者失败都会中止启动，避免「接口可访问但表不存在」。
func (d *DB) Migrate(ctx context.Context) error {
	if err := runMigrations(ctx, d.Pool, businessMigrations, "migrations"); err != nil {
		return fmt.Errorf("migrate business database: %w", err)
	}
	if err := runMigrations(ctx, d.Audit, auditMigrations, "migrations/audit"); err != nil {
		return fmt.Errorf("migrate audit database: %w", err)
	}
	return nil
}

// runMigrations 对单个池执行指定目录下所有迁移文件。
//
// 参数：
//   - ctx：执行上下文。
//   - pool：目标数据库连接池。
//   - fs：嵌入的迁移文件系统（businessMigrations 或 auditMigrations）。
//   - dir：fs 内的目录名（"migrations" 或 "migrations/audit"），只处理其下的普通文件。
//
// 返回值：error —— 读目录或执行任一 SQL 失败；错误信息带具体文件名。
//
// 关键副作用：执行 DDL 修改目标库 schema。顺序按文件名字典序（sort.Strings），
//
//	因此迁移文件必须用递增编号命名（NNNN_*.sql）以保证依赖顺序正确。
//
// 注意事项：跳过子目录，只执行普通文件；SQL 原文直接 Exec，不做参数化（DDL 无法参数化），
//
//	因此迁移文件必须完全受控于本仓库、不含用户输入。
func runMigrations(ctx context.Context, pool *pgxpool.Pool, fs embed.FS, dir string) error {
	entries, err := fs.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		b, err := fs.ReadFile(dir + "/" + name)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(b)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// Healthy 供 /healthz 使用：对业务库与审计库各做一次 Ping，两者都通才算健康。
//
// 参数：ctx —— 调用方上下文；内部套 2s 超时，避免健康检查拖慢接口或被慢 DB 挂住。
// 返回值：error —— 任一库不可达；错误信息标明是哪个库，便于告警定位。
//
// 副作用：只读探测，不修改任何状态。
// 注意事项：为每个库复用同一个带超时的 ctx——若第一个 Ping 耗尽超时，第二个会立即失败；
//
//	这是有意的「整体 2s 内返回」语义，而非每个库各 2s。
func (d *DB) Healthy(ctx context.Context) error {
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := d.Pool.Ping(c); err != nil {
		return fmt.Errorf("business database: %w", err)
	}
	if err := d.Audit.Ping(c); err != nil {
		return fmt.Errorf("audit database: %w", err)
	}
	return nil
}
