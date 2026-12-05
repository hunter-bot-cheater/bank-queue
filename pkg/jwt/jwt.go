// Package jwt 负责签发和验证本服务使用的 token。
// 服务签发两种 token。access 随请求发送，有效期短。refresh 只在刷新接口使用一次，由 session 包登记和撤销。
// 拆成两段能缩短泄露窗口，同时避免用户每十几分钟就被迫重新登录。
package jwt

import (
	"errors"
	"fmt"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
)

const issuer = "bank-queue"

// token 类型常量。
// 验签后必须比对 token_type，防止长效 refresh 被当成 access 使用。
const (
	AccessTokenType  = "access"
	RefreshTokenType = "refresh"
)

const (
	minTTL = time.Minute
	maxTTL = 90 * 24 * time.Hour
)

// errInvalidToken 对外统一成一种错误。
// 过期、签名错、算法错、类型错都归到这里，调用方只需要让用户重新登录。
var errInvalidToken = errors.New("token is invalid or expired")

// Manager 持有签名密钥与两类 token 的有效期。
// 进程启动时创建一个实例，注入中间件与 session 服务。
type Manager struct {
	secret     string
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// Claims 是 token 中允许携带的身份信息。
// jti 与 fid 只有 refresh 会填，分别用于单次消费和整条刷新链撤销。
type Claims struct {
	UserID    uint   `json:"user_id"`
	TokenType string `json:"token_type"`
	FamilyID  string `json:"fid,omitempty"`
	jwtlib.RegisteredClaims
}

// NewManager 校验配置并创建 JWT 管理器。
// 两个有效期都限制在 1 分钟到 90 天，refresh 必须比 access 长。
func NewManager(secret string, accessTTL, refreshTTL time.Duration) (*Manager, error) {
	if secret == "" {
		return nil, errors.New("jwt secret is required")
	}
	if accessTTL < minTTL || accessTTL > maxTTL {
		return nil, fmt.Errorf("access ttl must be between %s and %s", minTTL, maxTTL)
	}
	if refreshTTL < minTTL || refreshTTL > maxTTL {
		return nil, fmt.Errorf("refresh ttl must be between %s and %s", minTTL, maxTTL)
	}
	if refreshTTL <= accessTTL {
		return nil, errors.New("refresh ttl must be longer than access ttl")
	}
	return &Manager{secret: secret, accessTTL: accessTTL, refreshTTL: refreshTTL}, nil
}

// AccessTTL 返回 access token 有效期。
// 登录接口用它填 expires_in，前端据此提前刷新。
func (m *Manager) AccessTTL() time.Duration {
	return m.accessTTL
}

// RefreshTTL 返回 refresh token 有效期。
// session 服务用它设置 Redis 键的过期时间。
func (m *Manager) RefreshTTL() time.Duration {
	return m.refreshTTL
}

// SignAccess 为指定用户签发 access token。
// access 不携带 jti，服务端无法单独撤销，因此有效期必须短。
func (m *Manager) SignAccess(userID uint) (string, error) {
	return m.sign(userID, AccessTokenType, "", "", m.accessTTL)
}

// SignRefresh 为指定用户签发 refresh token。
// jti 与 familyID 由调用方生成并登记，服务端靠它们判断重用与撤销范围。
func (m *Manager) SignRefresh(userID uint, jti, familyID string) (string, error) {
	if jti == "" || familyID == "" {
		return "", errors.New("refresh token requires jti and family id")
	}
	return m.sign(userID, RefreshTokenType, jti, familyID, m.refreshTTL)
}

// sign 是两类 token 共用的签发逻辑。
// 只取一次当前时间，保证 iat 与 exp 使用同一基准。
func (m *Manager) sign(userID uint, tokenType, jti, familyID string, ttl time.Duration) (string, error) {
	if userID == 0 {
		return "", errors.New("user id must be greater than zero")
	}

	// Claims 里同时写 user_id 与 Subject。
	// 验证时两者都要匹配，篡改其中一项就无法通过校验。
	now := time.Now()
	claims := Claims{
		UserID:    userID,
		TokenType: tokenType,
		FamilyID:  familyID,
		RegisteredClaims: jwtlib.RegisteredClaims{
			Issuer:    issuer,
			Subject:   fmt.Sprintf("%d", userID),
			ID:        jti,
			IssuedAt:  jwtlib.NewNumericDate(now),
			ExpiresAt: jwtlib.NewNumericDate(now.Add(ttl)),
		},
	}

	token := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.secret))
}

// ParseAccess 验证并返回用户 id。
// 验签、算法、issuer、过期时间与 token 类型全部在这里完成。
func (m *Manager) ParseAccess(tokenString string) (uint, error) {
	claims, err := m.parse(tokenString, AccessTokenType)
	if err != nil {
		return 0, err
	}
	return claims.UserID, nil
}

// ParseRefresh 验证并返回用户 id、jti 与 familyID。
// jti 或 familyID 缺失时按非法 token 处理，否则这条 refresh 无法被撤销。
func (m *Manager) ParseRefresh(tokenString string) (uint, string, string, error) {
	claims, err := m.parse(tokenString, RefreshTokenType)
	if err != nil {
		return 0, "", "", err
	}
	if claims.ID == "" || claims.FamilyID == "" {
		return 0, "", "", errInvalidToken
	}
	return claims.UserID, claims.ID, claims.FamilyID, nil
}

// parse 是两类 token 共用的验签逻辑。
// 库只验证注册声明，业务声明在这里补校验。
func (m *Manager) parse(tokenString, wantType string) (*Claims, error) {
	if tokenString == "" {
		return nil, errInvalidToken
	}

	claims := &Claims{}
	token, err := jwtlib.ParseWithClaims(
		tokenString,
		claims,
		func(token *jwtlib.Token) (any, error) {
			return []byte(m.secret), nil
		},
		// 显式限定算法挡住 alg=none 降级攻击。
		// issuer、过期时间与签发时间都作为必检项交给库处理。
		jwtlib.WithValidMethods([]string{jwtlib.SigningMethodHS256.Alg()}),
		jwtlib.WithIssuer(issuer),
		jwtlib.WithExpirationRequired(),
		jwtlib.WithIssuedAt(),
	)
	if err != nil || token == nil || !token.Valid {
		return nil, errInvalidToken
	}

	// 注册声明合法不代表业务声明合法。
	// 这里补查用户 id、token 类型与 Subject，缺一项都不能放行。
	if claims.UserID == 0 || claims.TokenType != wantType {
		return nil, errInvalidToken
	}
	if claims.Subject != fmt.Sprintf("%d", claims.UserID) {
		return nil, errInvalidToken
	}
	return claims, nil
}
