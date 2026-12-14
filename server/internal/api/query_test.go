// Package api 的 SQL 过滤条件构造器单测：验证参数化绑定与空条件处理，
// 确保用户输入不会进入 SQL 文本（注入防护回归）。
package api

import (
	"reflect"
	"testing"
)

// TestBuildFilter 表驱动验证 buildFilter：无过滤返回空子句、单/多条件拼接、
// 类型转换后缀（::uuid）、占位符编号递增与参数顺序一致。
func TestBuildFilter(t *testing.T) {
	tests := []struct {
		name    string
		filters []filterValue
		wantSQL string
		wantArg []any
	}{
		{
			name:    "no filters",
			filters: []filterValue{{"status", "", ""}, {"cluster_id", "", "::uuid"}},
			wantSQL: "",
			wantArg: []any{},
		},
		{
			name:    "one filter",
			filters: []filterValue{{"status", "RUNNING", ""}, {"cluster_id", "", "::uuid"}},
			wantSQL: "where status = $1",
			wantArg: []any{"RUNNING"},
		},
		{
			name:    "two filters with cast",
			filters: []filterValue{{"status", "RUNNING", ""}, {"cluster_id", "abc", "::uuid"}},
			wantSQL: "where status = $1 and cluster_id = $2::uuid",
			wantArg: []any{"RUNNING", "abc"},
		},
		{
			name:    "skip empty middle",
			filters: []filterValue{{"capability", "", ""}, {"health", "HEALTH_OK", ""}},
			wantSQL: "where health = $1",
			wantArg: []any{"HEALTH_OK"},
		},
		{
			name:    "injection attempt stays a parameter",
			filters: []filterValue{{"status", "x' or 1=1 --", ""}},
			wantSQL: "where status = $1",
			wantArg: []any{"x' or 1=1 --"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotSQL, gotArg := buildFilter(tc.filters)
			if gotSQL != tc.wantSQL {
				t.Fatalf("SQL = %q, want %q", gotSQL, tc.wantSQL)
			}
			if !reflect.DeepEqual(gotArg, tc.wantArg) {
				t.Fatalf("args = %#v, want %#v", gotArg, tc.wantArg)
			}
		})
	}
}
