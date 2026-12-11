package task

import (
	"testing"
	"time"
)

func TestBackoffDelay(t *testing.T) {
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 1 * time.Second}, // invalid input also uses the first step; must not panic
		{1, 1 * time.Second},
		{2, 5 * time.Second},
		{3, 30 * time.Second},
		{4, 2 * time.Minute},
		{5, 10 * time.Minute},
		{99, 10 * time.Minute}, // above the cap, keep the last step
	}
	for _, tc := range cases {
		t.Run(tc.want.String(), func(t *testing.T) {
			if got := BackoffDelay(tc.attempt); got != tc.want {
				t.Fatalf("BackoffDelay(%d) = %s, want %s", tc.attempt, got, tc.want)
			}
		})
	}
}

func TestMaxAttemptsMatchesBackoffSteps(t *testing.T) {
	// 改死信上限时必须同步改退避序列，否则第 N 次重试会用到未定义的档位
	if MaxAttempts != len(backoffSteps) {
		t.Fatalf("MaxAttempts=%d differs from backoff steps %d", MaxAttempts, len(backoffSteps))
	}
}

func TestIdempotencyKey(t *testing.T) {
	k1 := IdempotencyKey("cluster-1", "pool.create", map[string]any{"b": 2, "a": 1})
	k2 := IdempotencyKey("cluster-1", "pool.create", map[string]any{"a": 1, "b": 2})
	if k1 != k2 {
		t.Fatal("map key order must not affect idempotency key")
	}
	if len(k1) != 64 {
		t.Fatalf("sha256 hex length should be 64, got %d", len(k1))
	}

	distinct := []struct {
		name string
		key  string
	}{
		{"different cluster", IdempotencyKey("cluster-2", "pool.create", map[string]any{"a": 1, "b": 2})},
		{"different task type", IdempotencyKey("cluster-1", "osd.create", map[string]any{"a": 1, "b": 2})},
		{"different params", IdempotencyKey("cluster-1", "pool.create", map[string]any{"a": 1, "b": 3})},
		{"nil params", IdempotencyKey("cluster-1", "pool.create", nil)},
	}
	for _, tc := range distinct {
		t.Run(tc.name, func(t *testing.T) {
			if tc.key == k1 {
				t.Fatal("different business inputs must not collide")
			}
		})
	}

	// 字段间必须有分隔符，否则 ("ab","c") 与 ("a","bc") 会拼出同样的串
	if IdempotencyKey("ab", "c", nil) == IdempotencyKey("a", "bc", nil) {
		t.Fatal("concatenated fields lack separators, causing collisions")
	}
}

func TestValidateType(t *testing.T) {
	cases := []struct {
		taskType string
		wantErr  bool
	}{
		{"cluster.create", false},
		// Types without an end-to-end handler must be rejected (review finding 2.3).
		{"host.precheck", true},
		{"pool.create", true},
		{"osd.create", true},
		{"cluster.import", true},
		{"", true},
		{"unknown.task", true},
		{"pool.create; drop table users", true},
	}
	for _, tc := range cases {
		t.Run(tc.taskType, func(t *testing.T) {
			err := ValidateType(tc.taskType)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateType(%q) err=%v，wantErr=%v", tc.taskType, err, tc.wantErr)
			}
		})
	}
}
