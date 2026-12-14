// Package api 的分页解析与响应封装单测。
// 重点锁定「空列表输出 [] 而非 null」这一前端契约。
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// testContext 构造一个带请求的 gin 测试上下文与响应记录器。
// 参数：method（HTTP 方法）、target（含 query 的 URL）。
// 返回值：gin.Context 与 httptest.ResponseRecorder（用于检查响应）。
// 副作用：设置 gin.TestMode；不启动服务器。
func testContext(method, target string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, nil)
	return c, w
}

// TestParsePagination 表驱动验证分页解析：默认值、正常值、size 截断上限、
// 非法值回退默认、page/size 为 0 的边界处理。
func TestParsePagination(t *testing.T) {
	cases := []struct {
		name   string
		query  string
		page   int
		size   int
		offset int
	}{
		{"default", "", 1, 20, 0},
		{"second page", "?page=2&size=10", 2, 10, 10},
		{"third page", "?page=3&size=5", 3, 5, 10},
		{"size clamped to max", "?size=1000", 1, 100, 0},
		{"invalid values fall back to defaults", "?page=abc&size=-1", 1, 20, 0},
		{"page zero", "?page=0&size=0", 1, 20, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := testContext(http.MethodGet, "/v1/tasks"+tc.query)
			p := parsePagination(c)
			if p.Page != tc.page || p.Size != tc.size || p.Offset != tc.offset {
				t.Fatalf("= %+v, want page=%d size=%d offset=%d", p, tc.page, tc.size, tc.offset)
			}
		})
	}
}

// TestPageResultEmptyItemsIsArray 守住前端契约：空列表必须序列化为 [] 而非 null，
// 否则前端 .map 会崩溃；同时校验 total/page/size 字段正确输出。
func TestPageResultEmptyItemsIsArray(t *testing.T) {
	// 空列表必须输出 [] 而不是 null，否则前端 .map 会炸
	items := make([]taskListItem, 0)
	body, err := json.Marshal(pageResult(items, 0, pagination{Page: 1, Size: 20}))
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	arr, ok := got["items"].([]any)
	if !ok || len(arr) != 0 {
		t.Fatalf("items should be empty array, got %v (body=%s)", got["items"], body)
	}
	if got["total"] != float64(0) || got["page"] != float64(1) || got["size"] != float64(20) {
		t.Fatalf("pagination fields incorrect: %s", body)
	}
}
