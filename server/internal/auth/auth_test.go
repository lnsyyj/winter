package auth

import (
	"strings"
	"testing"
	"time"
)

const testSecret = "0123456789abcdef0123456789abcdef"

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
