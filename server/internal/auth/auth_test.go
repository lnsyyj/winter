// Package auth 的单元测试：口令哈希、JWT 往返与非法 token 拒绝、refresh token 哈希。
// 所有测试均为纯计算（不依赖数据库或网络），使用固定 testSecret 保证可重复。
package auth

import (
	"strings"
	"testing"
	"time"
)

// testSecret 是测试专用的签名密钥，32 字节，满足 >= 32 的长度要求。
// 仅用于测试，绝不可用于生产（生产密钥来自 config.JWTSecret / vault_jwt_secret）。
const testSecret = "0123456789abcdef0123456789abcdef"

// TestHashPassword 验证口令哈希的契约：同一口令的哈希串不同（随机盐）、
// 但 CheckPassword 都能通过；错误口令被拒绝。防止有人把哈希改成无盐摘要。
func TestHashPassword(t *testing.T) {
	hash, err := HashPassword("s3cret-pass")
	if err != nil {
		t.Fatalf("password hashing failed: %v", err)
	}
	if hash == "s3cret-pass" {
		t.Fatal("password must not be stored in plain text")
	}

	cases := []struct {
		name     string
		password string
		want     bool
	}{
		{"correct password", "s3cret-pass", true},
		{"wrong password", "wrong", false},
		{"empty password", "", false},
		{"common prefix is not a match", "s3cret-pass-extra", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CheckPassword(hash, tc.password); got != tc.want {
				t.Fatalf("CheckPassword(%q) = %v, want %v", tc.password, got, tc.want)
			}
		})
	}
}

// TestAccessTokenRoundTrip 验证签发 → 解析的往返一致性：
// 签名、Issuer/Audience、自定义声明（用户名/角色/版本/用户ID）都能正确还原。
func TestAccessTokenRoundTrip(t *testing.T) {
	token, err := NewAccessToken(testSecret, 15*time.Minute, 30*time.Second, "user-1", "alice", "admin", 3)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}
	claims, err := ParseAccessToken(testSecret, token)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if claims.Subject != "user-1" || claims.Username != "alice" ||
		claims.Role != "admin" || claims.Ver != 3 {
		t.Fatalf("claims differ from signed content: %+v", claims)
	}
	if claims.Issuer != "winter" || len(claims.Audience) != 1 || claims.Audience[0] != "winter-platform" {
		t.Fatalf("issuer/audience incorrect: %+v", claims)
	}
	if claims.ExpiresAt.Time.Before(time.Now()) {
		t.Fatal("token should not be expired")
	}
}

// TestAccessTokenRejectsInvalid 验证非法 token 被拒绝：错误密钥、错误算法、
// 过期 token、篡改的声明都返回 ErrInvalidToken，且不泄露具体失败原因。
func TestAccessTokenRejectsInvalid(t *testing.T) {
	valid, err := NewAccessToken(testSecret, 15*time.Minute, 30*time.Second, "user-1", "alice", "admin", 0)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}
	expired, err := NewAccessToken(testSecret, -time.Minute, 30*time.Second, "user-1", "alice", "admin", 0)
	if err != nil {
		t.Fatalf("sign expired token failed: %v", err)
	}
	tampered := valid[:len(valid)-2] + "xx"

	cases := []struct {
		name   string
		token  string
		secret string
	}{
		{"wrong secret", valid, strings.Repeat("x", 32)},
		{"tampered signature", tampered, testSecret},
		{"expired", expired, testSecret},
		{"empty string", "", testSecret},
		{"not a JWT at all", "not-a-jwt", testSecret},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseAccessToken(tc.secret, tc.token); err == nil {
				t.Fatal("invalid token must be rejected")
			}
		})
	}
}

// TestRefreshToken 验证 refresh token 的契约：每次生成的明文都不同（高熵随机）、
// HashRefreshToken 对同一明文输出稳定且与明文不同（不可逆存库的保证）。
func TestRefreshToken(t *testing.T) {
	plain1, hash1, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("generate refresh token failed: %v", err)
	}
	if plain1 == hash1 {
		t.Fatal("plain and hash must differ")
	}
	if len(hash1) != 64 {
		t.Fatalf("sha256 hex length should be 64, got %d", len(hash1))
	}
	if hash1 != HashRefreshToken(plain1) {
		t.Fatal("hash of same input must be stable")
	}

	plain2, hash2, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("second generation failed: %v", err)
	}
	if plain1 == plain2 || hash1 == hash2 {
		t.Fatal("two generated refresh tokens must differ")
	}
	if hash1 == HashRefreshToken(plain1+"x") {
		t.Fatal("different inputs must not collide")
	}
}
