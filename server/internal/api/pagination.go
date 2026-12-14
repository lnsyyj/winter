// Package api 的列表分页解析与响应封装。
// 设计：非法/越界的查询参数取安全默认值而非报错——QueryString 来自浏览器，
// 拼错一个参数不应让整页 400。
package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

// pagination 是解析后的分页参数。
// 字段含义：
//   - Page：1-based 页码；
//   - Size：每页条数，受 MaxPageSize 截断；
//   - Offset：SQL LIMIT/OFFSET 用的偏移量（(Page-1)*Size），json:"-" 不对外输出。
//
// 副作用：无——纯数据载体。
type pagination struct {
	Page   int `json:"page"`
	Size   int `json:"size"`
	Offset int `json:"-"`
}

// parsePagination 用内置默认值（20/100）解析分页参数，供无 Server 配置的调用方与测试使用。
// 参数：c —— gin 上下文（读取 query 参数 page/size）。
// 返回值：解析并截断后的 pagination。副作用：无——纯解析，不写 context。
func parsePagination(c *gin.Context) pagination {
	return paginationFrom(c, 20, 100)
}

// parsePagination（方法版本）用配置中的边界（s.cfg.DefaultPageSize/MaxPageSize）解析分页。
// 参数：c —— gin 上下文。返回值：解析后的 pagination。
// 关键行为：非法（非数字/<=0）的 page/size 取默认值，超出上限的 size 被截断，
//
//	而不是返回 400——浏览器拼错参数不应让整页失败。
//
// 副作用：无——纯解析。运行时代码应使用本方法而非包级函数，以遵守三级配置。
func (s *Server) parsePagination(c *gin.Context) pagination {
	return paginationFrom(c, s.cfg.DefaultPageSize, s.cfg.MaxPageSize)
}

// paginationFrom 是分页解析的实际实现，供包级函数与方法版本共用。
//
// 参数：
//   - c：gin 上下文，读取 query 参数 page/size；
//   - defaultSize：未提供或非法 size 时的默认值；
//   - maxSize：size 上限，超出则截断。
//
// 返回值：pagination（含计算好的 Offset）。副作用：无——纯解析。
func paginationFrom(c *gin.Context, defaultSize, maxSize int) pagination {
	p := pagination{Page: 1, Size: defaultSize}
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		p.Page = v
	}
	if v, err := strconv.Atoi(c.Query("size")); err == nil && v > 0 {
		p.Size = v
	}
	if p.Size > maxSize {
		p.Size = maxSize
	}
	p.Offset = (p.Page - 1) * p.Size
	return p
}

// pageResult 按《API 与数据模型设计》§1 组装统一的分页响应 {items,total,page,size}。
//
// 参数：
//   - items：当前页的数据切片；调用方应保证空列表传空切片而非 nil，
//     否则 JSON 会输出 null 导致前端 .map 崩溃（见 pagination_test.go）；
//   - total：符合条件的总条数（用于前端分页控件）；
//   - p：当前分页参数（提供 page/size）。
//
// 返回值：gin.H，由 gin 序列化为 JSON。副作用：无——纯组装。
func pageResult(items any, total int, p pagination) gin.H {
	return gin.H{"items": items, "total": total, "page": p.Page, "size": p.Size}
}
