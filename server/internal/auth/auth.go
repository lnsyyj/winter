// Package auth 负责口令哈希、JWT 签发/校验与 refresh token 生成。
//
// 职责与位置：被 api 层（登录、鉴权中间件）与 db 层（创建管理员时哈希口令）调用；
// 本包不访问数据库，纯计算，因此易于单测。
//
// 设计（ADR-34）：
//   - access token 是短命 JWT（默认 15m），校验时只验签名与声明，不查库——低延迟；
//   - refresh token 是不透明随机串，库里只存 SHA-256 哈希，泄库也无法直接使用；
//   - 撤销分两级：users.token_version 变更使该用户全部 access 失效（JWT 中带 ver 声明），
//     refresh_tokens.revoked_at 使单个会话失效。
//
// 不变量：本包所有函数均为纯函数（无外部副作用），除了底层的密码学随机数读取。
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// ErrInvalidToken 是 token 校验失败的统一错误哨兵。
// 用途：ParseAccessToken 刻意不暴露 jwt 库的具体错误（避免泄露签名/过期细节），
// 调用方用 errors.Is(err, ErrInvalidToken) 判断即可，统一映射为 401 UNAUTHORIZED。
var ErrInvalidToken = errors.New("invalid token")

// Claims 是 access token 携带的自定义声明集，嵌入 jwt.RegisteredClaims 复用标准声明。
//
// 字段含义与影响：
//   - Username：用户名，供 API 层展示与审计记录，不用于鉴权判定。
//   - Role：角色（如 "admin"），鉴权中间件据此判断接口权限（见 RequireRole）。
//   - Ver：token_version 快照；与数据库 users.token_version 比对，不一致即视为已撤销，
//     这是「全员失效」机制的核心——改口令或禁用用户时递增该版本即可。
//   - RegisteredClaims：标准声明，其中 Subject=userID、Issuer="winter"、
//     Audience=["winter-platform"]、IssuedAt/NotBefore/ExpiresAt 控制时间窗。
//
// 注意事项：JWT 载荷只是签名保护（非加密），不要在 Claims 中放入敏感信息。
type Claims struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	Ver      int    `json:"ver"`
	jwt.RegisteredClaims
}

// HashPassword 用 bcrypt（默认 cost）把明文口令哈希为可存库的字符串。
//
// 参数：pw —— 明文口令；空字符串也会被哈希（是否允许为空由调用方判断）。
// 返回值：bcrypt 哈希串（含算法标识、cost、盐与摘要），可直接存入 users.password_hash；
//
//	error 仅在 bcrypt 内部生成器失败时返回，实际极少发生。
//
// 副作用：无外部副作用——纯计算，随机盐由 bcrypt 内部生成。
// 注意事项：bcrypt 是慢哈希，刻意消耗 CPU 以抵御暴力破解；不要用于高频路径。
//
//	校验必须用 CheckPassword，不可直接比较哈希字符串。
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword 校验明文口令是否与 bcrypt 哈希匹配。
//
// 参数：
//   - hash：库中的 bcrypt 哈希串；格式非法时视为不匹配（返回 false，不报错）。
//   - pw：待校验的明文口令。
//
// 返回值：true 表示匹配；false 表示不匹配或哈希格式错误——两者不区分，
//
//	避免通过错误差异探测库中数据（用户名不存在与口令错误应表现一致）。
//
// 副作用：无——纯计算，不修改 hash 或 pw。
// 注意事项：与 HashPassword 成对使用；不要对同一口令反复调用（bcrypt 开销大），
//
//	登录成功后应签发 token 而非每次请求都校验口令。
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// NewAccessToken 签发一个 HS256 签名的 access token（JWT 字符串）。
//
// 参数：
//   - secret：HMAC 签名密钥（config.JWTSecret，>= 32 字节）；泄露即可伪造 token。
//   - ttl：有效期，决定 ExpiresAt = now + ttl；同时供调用方设置 Cookie 的 MaxAge。
//   - clockSkew：NotBefore 向前回拨的容差（config.JWTClockSkew，默认 30s），
//     容忍多副本间时钟偏差；必须 >= 0，由 config.Load 校验。
//   - userID：用户 UUID，写入 Subject，是鉴权后取用户身份的依据。
//   - username：用户名，写入自定义声明，仅用于展示与审计。
//   - role：角色，写入自定义声明，供 API 层权限判断。
//   - ver：当前 token_version，写入自定义声明；数据库中该值变更后本 token 失效。
//
// 返回值：签名后的 JWT 字符串（三段式 base64url），或签名失败时的 error。
//
// 副作用：读取系统时间（time.Now）；不访问数据库、不写状态。
// 注意事项：Issuer/Audience 是固定的 "winter"/"winter-platform"，
//
//	ParseAccessToken 会强制校验，伪造其他来源的 token 一律拒绝。
func NewAccessToken(secret string, ttl, clockSkew time.Duration, userID, username, role string, ver int) (string, error) {
	now := time.Now()
	claims := Claims{
		Username: username,
		Role:     role,
		Ver:      ver,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    "winter",
			Audience:  jwt.ClaimStrings{"winter-platform"},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-clockSkew)),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

// ParseAccessToken 校验并解析 access token。
//
// 参数：
//   - secret：HMAC 签名密钥，必须与签发时一致；不匹配则签名校验失败。
//   - token：客户端带来的 JWT 字符串（通常从 HttpOnly Cookie 读取）。
//
// 返回值：
//   - *Claims：解析出的声明集，含用户身份、角色、版本与时间窗；
//   - error：任何校验失败统一返回 ErrInvalidToken（不暴露具体原因，防止信息泄露）。
//
// 校验内容（由 jwt.ParseWithClaims 与选项完成）：
//  1. 签名算法必须是 HMAC 家族——防止 "alg:none" 攻击；
//  2. 签名与 secret 匹配；
//  3. Issuer="winter"、Audience 含 "winter-platform"；
//  4. 时间窗有效（NotBefore <= now < ExpiresAt，含 clockSkew 容差）。
//
// 副作用：纯解析，无外部副作用。
// 注意事项：本函数**不查库**——token_version 是否与数据库一致由 API 层额外比对；
//
//	解析成功不代表用户仍有效，鉴权中间件必须完成版本检查后才放行。
func ParseAccessToken(secret, token string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing algorithm: %v", t.Header["alg"])
		}
		return []byte(secret), nil
	}, jwt.WithIssuer("winter"), jwt.WithAudience("winter-platform"))
	if err != nil {
		return nil, ErrInvalidToken
	}
	c, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, ErrInvalidToken
	}
	return c, nil
}

// NewRefreshToken 生成一对 refresh token（明文 + 哈希）。
//
// 参数：无——随机源为 crypto/rand。
//
// 返回值（命名返回）：
//   - plain：URL 安全的不透明随机串（32 字节随机数经 base64url 编码），
//     只通过 HttpOnly Cookie 返回给客户端一次；
//   - hash：plain 的 SHA-256 十六进制摘要，供调用方存入 refresh_tokens.token_hash；
//   - err：随机数生成失败时的错误（系统熵源异常，极少发生）。
//
// 关键副作用：无外部副作用——纯生成，不写库、不发请求。
// 安全约定：数据库只存 hash，明文不落盘、不入日志；即使泄库也无法反推出可用 token。
// 用法：登录/刷新时调用，把 hash 写库、plain 设 Cookie；后续刷新用 HashRefreshToken 比对。
func NewRefreshToken() (plain, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	plain = base64.RawURLEncoding.EncodeToString(buf)
	return plain, HashRefreshToken(plain), nil
}

// HashRefreshToken 把 refresh token 明文哈希为可存库/可比对的字符串。
//
// 参数：plain —— 客户端带来的 refresh token 明文。
// 返回值：SHA-256 摘要的十六进制小写字符串（64 字符）。
//
// 副作用：无——纯计算，确定性输出（同样的 plain 永远得到同样的 hash）。
// 注意事项：这里用快速哈希 SHA-256 而非 bcrypt，因为 refresh token 本身是
//
//	高熵随机串（32 字节），不需要慢哈希防暴力；且刷新是高频路径，需低延迟。
//	比对时必须用恒定时间比较（若调用方直接 == 比较，理论上有时序侧信道风险，
//	当前实现在数据库层按 hash 精确查询，由 PG 负责匹配）。
func HashRefreshToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
