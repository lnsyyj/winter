// Package api 的统一错误响应单测，验证 APIError 格式与 trace_id 的可选输出。
package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestFailReturnsUnifiedError 验证 fail() 输出统一错误体（code/message/trace_id），
// 且状态码与 Abort 行为正确。
func TestFailReturnsUnifiedError(t *testing.T) {
	c, w := testContext(http.MethodGet, "/v1/me")
	c.Set("trace_id", "trace-123")

	fail(c, http.StatusForbidden, codeForbidden, "permission denied")

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	var got APIError
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("response is not JSON: %v (body=%s)", err, w.Body.String())
	}
	if got.Code != codeForbidden || got.Message != "permission denied" || got.TraceID != "trace-123" {
		t.Fatalf("error body does not match contract: %+v", got)
	}
	if got.Details != nil {
		t.Fatalf("details should be omitted when empty: %+v", got)
	}
}

// TestFailWithoutTraceOmitsField 验证无 trace_id 时响应体通过 omitempty 省略该字段，
// 不输出空字符串（避免前端误判有审计链）。
func TestFailWithoutTraceOmitsField(t *testing.T) {
	c, w := testContext(http.MethodPost, "/v1/auth/login")
	fail(c, http.StatusUnauthorized, codeUnauthorized, "invalid username or password")

	var raw map[string]any
	if err := json.NewDecoder(w.Body).Decode(&raw); err != nil {
		t.Fatalf("response is not JSON: %v", err)
	}
	if _, ok := raw["trace_id"]; ok {
		t.Fatalf("request without intent should not carry trace_id: %v", raw)
	}
	if raw["code"] != codeUnauthorized {
		t.Fatalf("business code incorrect: %v", raw)
	}
}
