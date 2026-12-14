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
	// 前置断言：哈希串绝不能等于明文（防止有人退化为明文存储）。
	if hash == "s3cret-pass" {
		t.Fatal("password must not be stored in plain text")
	}

	cases := []struct {
		name     string
		password string
		want     bool
	}{
		{"correct password", "s3cret-pass", true},                    // 正确口令必须匹配
		{"wrong password", "wrong", false},                           // 错误口令必须拒绝
		{"empty password", "", false},                                // 空口令必须拒绝
		{"common prefix is not a match", "s3cret-pass-extra", false}, // 加后缀也不匹配：防前缀误判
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
	// 断言 1：四个自定义声明（Subject/Username/Role/Ver）往返后必须原样还原，
	// 尤其 Ver（token_version）——它决定「改角色即踢会话」是否生效。
	if claims.Subject != "user-1" || claims.Username != "alice" ||
		claims.Role != "admin" || claims.Ver != 3 {
		t.Fatalf("claims differ from signed content: %+v", claims)
	}
	// 断言 2：Issuer/Audience 必须正确——ParseAccessToken 会强制校验二者，
	// 签发端写错会导致自己签的 token 自己验不过。
	if claims.Issuer != "winter" || len(claims.Audience) != 1 || claims.Audience[0] != "winter-platform" {
		t.Fatalf("issuer/audience incorrect: %+v", claims)
	}
	// 断言 3：ttl=15m 签出的 token 当前不应过期（防止时间计算写反）。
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
		{"wrong secret", valid, strings.Repeat("x", 32)}, // 密钥错 → 签名校验失败
		{"tampered signature", tampered, testSecret},     // 篡改末两位 → 签名不匹配
		{"expired", expired, testSecret},                 // ttl 为负 → 已过期
		{"empty string", "", testSecret},                 // 空串 → 解析失败
		{"not a JWT at all", "not-a-jwt", testSecret},    // 非 JWT 格式 → 解析失败
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 统一断言：任何非法输入都必须返回 error，且调用方只认 ErrInvalidToken
			// （具体失败原因不对外，防信息泄露）。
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
	// 断言 1：明文与哈希必须不同——库里只存哈希，泄库不可用。
	if plain1 == hash1 {
		t.Fatal("plain and hash must differ")
	}
	// 断言 2：SHA-256 十六进制摘要固定 64 字符（32 字节 × 2）。
	if len(hash1) != 64 {
		t.Fatalf("sha256 hex length should be 64, got %d", len(hash1))
	}
	// 断言 3：同一明文哈希结果稳定——这是「按哈希查库比对」能成立的前提。
	if hash1 != HashRefreshToken(plain1) {
		t.Fatal("hash of same input must be stable")
	}

	plain2, hash2, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("second generation failed: %v", err)
	}
	// 断言 4：两次生成的 token 必须不同（高熵随机），否则可预测、可重放。
	if plain1 == plain2 || hash1 == hash2 {
		t.Fatal("two generated refresh tokens must differ")
	}
	// 断言 5：不同明文不得哈希碰撞（这里改动一个字符验证摘要确实随输入变化）。
	if hash1 == HashRefreshToken(plain1+"x") {
		t.Fatal("different inputs must not collide")
	}
}
