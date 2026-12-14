// Package db 的本地管理员初始化逻辑。
// 与配置加载、连接池同属启动链的一环，由 server/main.go 在迁移之后调用。
package db

import (
	"context"
	"fmt"

	"github.com/lnsyyj/winter/server/internal/auth"
)

// EnsureAdmin 幂等创建 break-glass 本地管理员账号（ADR-21/ADR-34）。
//
// 为什么存在：目录服务（LDAP）故障时仍需一个可用的本地账号登录，因此该账号
// 独立于 LDAP，由程序在首次启动时自动创建。
//
// 参数：
//   - ctx：数据库操作上下文；取消则初始化失败、启动中止。
//   - username：管理员用户名（来自 config.AdminUser，默认 "admin"），不得为空。
//   - password：管理员明文口令（来自 config.AdminPassword），不得为空；
//     内部用 bcrypt 哈希后入库，明文不落盘、不入日志。
//
// 返回值：error —— 参数为空、哈希失败或数据库写入失败；成功返回 nil。
//
// 关键副作用：向业务库 users 表插入一行 role='admin' 的记录。
// 幂等性：SQL 用 `on conflict (username) do nothing`——用户名已存在时什么都不做，
//
//	绝不会因重启覆盖运维改过的口令（这是刻意的设计，ADR-34）。
//	因此「改管理员口令」必须走数据库或专门的变更流程，不能靠改配置重启。
//
// 注意事项：调用方在 password 为空时应跳过本函数（不生成默认弱口令），
//
//	否则任何部署都会有一个可预测的管理员口令，构成安全风险。
func (d *DB) EnsureAdmin(ctx context.Context, username, password string) error {
	if username == "" || password == "" {
		return fmt.Errorf("admin username and password must not be empty")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}
	_, err = d.Pool.Exec(ctx, `
		insert into users (username, password_hash, role)
		values ($1, $2, 'admin')
		on conflict (username) do nothing`, username, hash)
	if err != nil {
		return fmt.Errorf("create local admin: %w", err)
	}
	return nil
}
