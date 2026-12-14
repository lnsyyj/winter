// Package task 的任务类型与状态白名单定义。
// 这些映射是安全边界（防止提交无执行路径的任务类型），由 api 层提交任务时调用。
package task

import "fmt"

// AllowedTypes 只列出已具备端到端执行路径的任务类型；这是安全边界，不是便利清单。
//
// 为什么严格：提交一个没有 handler 或 Agent 模板的类型，会创建一个永远无法执行的任务，
// 造成「看板显示已派单但永不完成」的假象。数据库的 CHECK 约束（0002 迁移）保留了更大的
// 7 类型集合作为纵深防御，但 API 层刻意更严格——只放行本表内的类型。
//
// 影响与约定：新增类型必须同时具备本表的登记、对应的 Agent 实现，并经 code review
// 与版本化发布；只改这一个 map 不足以让新类型真正可用。
// 并发安全：只读 map，初始化后不再修改，可被多 goroutine 安全读取。
var AllowedTypes = map[string]bool{
	"cluster.create": true,
}

// ValidStatuses 是合法任务状态集合，与 0001_business.sql 的 SQL CHECK 及 ADR-25 保持一致。
// 用途：api 层把用户传入的状态过滤参数与全集比对，防止非法值直接进入查询。
// 并发安全：只读 map，初始化后不修改。
var ValidStatuses = map[string]bool{
	"PENDING": true, "RUNNING": true, "RETRYING": true,
	"SUCCEEDED": true, "FAILED": true, "CANCELED": true, "DEAD_LETTER": true,
}

// IsValidStatus 判断 s 是否是合法的任务状态过滤值。
//
// 参数：s —— 待检查的状态字符串（通常来自列表接口的查询参数）。
// 返回值：true 表示在 ValidStatuses 中；false 表示非法。
// 副作用：无——只读 map 查询。
// 注意事项：本函数只做「值是否合法」判断，不负责大小写转换；调用方应约定大小写敏感。
func IsValidStatus(s string) bool {
	return ValidStatuses[s]
}

// ValidateType 校验任务类型是否在端到端已实现的白名单内。
//
// 参数：taskType —— 待提交的任务类型字符串（如 "cluster.create"）。
// 返回值：nil 表示允许提交；error 表示类型未实现，错误信息说明原因并要求白名单类型。
//
// 副作用：无——只读 AllowedTypes，不写库、不改状态。
// 安全意义：这是「不创建无法执行的任务」的第一道闸门，与数据库 CHECK 形成双层防御；
//
//	不要在调用方绕过本函数直接向 tasks 表插入任务。
func ValidateType(taskType string) error {
	if !AllowedTypes[taskType] {
		return fmt.Errorf("unknown task type %q: no end-to-end implementation; must be a whitelisted template", taskType)
	}
	return nil
}
