package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

type pagination struct {
	Page   int `json:"page"`
	Size   int `json:"size"`
	Offset int `json:"-"`
}

// parsePagination uses the built-in defaults (20/100). Kept for callers and
// tests that do not have a Server with configuration.
func parsePagination(c *gin.Context) pagination {
	return paginationFrom(c, 20, 100)
}

// parsePagination (method) applies configured bounds. Invalid or out-of-range values
// fall back to safe numbers instead of failing the whole request: the query
// string comes from a browser and a typo should not produce a 400.
func (s *Server) parsePagination(c *gin.Context) pagination {
	return paginationFrom(c, s.cfg.DefaultPageSize, s.cfg.MaxPageSize)
}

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

// pageResult 统一 {items, total, page, size}（《API 与数据模型设计》§1）
func pageResult(items any, total int, p pagination) gin.H {
	return gin.H{"items": items, "total": total, "page": p.Page, "size": p.Size}
}
