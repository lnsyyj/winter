// Package api 的可选过滤条件构造器（SQL 安全边界）。
// 本文件保证用户输入只作为参数绑定进入 SQL，绝不拼接进语句文本。
package api

import (
	"strconv"
	"strings"
)

// buildFilter 把可选过滤条件转换为参数化的 SQL WHERE 子句。
//
// 参数：filters —— filterValue 切片；value 为空的项被跳过（未提供的过滤条件）。
// 返回值：
//   - string：WHERE 子句（如 "where status = $1 and cluster_id = $2::uuid"）；
//     无有效过滤条件时返回 ""（调用方需处理无 WHERE 的情况）。
//   - []any：按顺序排列的参数值，占位符编号从 $1 开始递增；调用方追加自己的
//     limit/offset 占位符时必须从 len(args)+1 开始编号。
//
// 关键设计：本函数是纯函数（不连库、不改状态），因此查询构造可脱离数据库单测；
//
//	列列名来自硬编码的 filterValue.column，用户值只进 args，杜绝 SQL 注入。
//
// 注意事项：f.cast 是列名后的类型转换后缀（如 "::uuid"），必须是硬编码的可信值，
//
//	绝不能来自用户输入。
func buildFilter(filters []filterValue) (string, []any) {
	parts := make([]string, 0, len(filters))
	args := make([]any, 0, len(filters))
	for _, f := range filters {
		if f.value == "" {
			continue
		}
		parts = append(parts, f.column+" = $"+strconv.Itoa(len(args)+1)+f.cast)
		args = append(args, f.value)
	}
	if len(parts) == 0 {
		return "", args
	}
	return "where " + strings.Join(parts, " and "), args
}

// filterValue 描述一个可选过滤条件。
// 字段安全边界：
//   - column：可信列名，必须硬编码（禁止来自用户输入），否则构成 SQL 注入入口。
//   - value：不可信的查询参数值，只通过 $N 占位符绑定，不进 SQL 文本。
//   - cast：可选的类型转换后缀（如 "::uuid"），同样必须硬编码。
//
// 副作用：无——纯数据载体。
type filterValue struct {
	column string // trusted, hardcoded column name
	value  string // untrusted query parameter
	cast   string // optional cast, e.g. "::uuid"
}
