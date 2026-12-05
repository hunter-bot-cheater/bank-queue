// Package session 管理 refresh token 的签发、旋转与撤销。
// refresh 的价值在于服务端能撤销、用一次就作废，这依赖 Redis 登记表。
// 登录、刷新、登出三个入口共用这里的规则，避免规则散落出现缺口。
package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"

	"github.com/redis/go-redis/v9"

	"bank-queue/internal/domain"
	"bank-queue/internal/keys"
	"bank-queue/pkg/jwt"
)

// Tokens 是一次签发的结果，字段名直接对应登录与刷新接口的响应。
type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

// Service 负责双 token 的签发、旋转与撤销，是 refresh 的唯一入口。
// refresh 的状态全部存在 Redis，进程重启后已签发的票仍然有效。
type Service struct {
	jwt *jwt.Manager
	rdb *redis.Client
}

// NewService 创建 session 服务。两个依赖都在装配期校验过。
func NewService(jwtManager *jwt.Manager, rdb *redis.Client) *Service {
	return &Service{jwt: jwtManager, rdb: rdb}
}

// Issue 为刚登录的用户签发一对 token，并新建一条刷新链。
// 先登记再返回：登记失败时宁可报错，也不能发出服务端查不到 jti 的 refresh。
func (s *Service) Issue(ctx context.Context, userID uint) (Tokens, error) {
	familyID, err := randomID()
	if err != nil {
		return Tokens{}, fmt.Errorf("generate family id: %w", err)
	}
	return s.issueInFamily(ctx, userID, familyID)
}

// Refresh 用旧 refresh 换一对新 token，旧 jti 立刻作废。
// DEL 返回 0 时分两种情况：链已撤销属于普通失效；链还在说明旧票被复制，撤销整条链。
// Redis 故障时直接报错，不降级放行，否则旋转这道防线等于关闭。
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	userID, jti, familyID, err := s.jwt.ParseRefresh(refreshToken)
	if err != nil {
		return Tokens{}, domain.ErrInvalidRefresh
	}

	// 用 DEL 的返回值判首用，而不是先 GET 再 DEL。
	// 后者两步之间有窗口，同一个 refresh 并发刷新会双双通过。
	removed, err := s.rdb.Del(ctx, keys.RefreshTokenKey(userID, jti)).Result()
	if err != nil {
		return Tokens{}, fmt.Errorf("consume refresh token: %w", err)
	}
	if removed == 0 {
		exists, err := s.rdb.Exists(ctx, keys.RefreshFamilyKey(userID, familyID)).Result()
		if err != nil {
			return Tokens{}, fmt.Errorf("check refresh family: %w", err)
		}
		if exists == 0 {
			return Tokens{}, domain.ErrInvalidRefresh
		}
		if revokeErr := s.revokeFamily(ctx, userID, familyID); revokeErr != nil {
			slog.WarnContext(ctx, "revoke reused refresh family", "error", revokeErr)
		}
		return Tokens{}, domain.ErrRefreshReused
	}

	// family 恒等于「当前有效的 jti」。刷新后摘掉旧成员，
	// 否则成员数随刷新次数增长，且撤销时会多打一堆空 DEL。
	if err := s.rdb.SRem(ctx, keys.RefreshFamilyKey(userID, familyID), jti).Err(); err != nil {
		slog.WarnContext(ctx, "remove consumed jti from family", "error", err)
	}
	return s.issueInFamily(ctx, userID, familyID)
}

// Revoke 撤销一张 refresh 对应的整条刷新链。
// 解析失败直接返回成功：过期或伪造的票本来就没有登记，登出不该因此报错。
func (s *Service) Revoke(ctx context.Context, refreshToken string) error {
	userID, _, familyID, err := s.jwt.ParseRefresh(refreshToken)
	// 能解析出 family 才需要撤销，解析失败说明这张票本来就没登记过。
	if err == nil {
		return s.revokeFamily(ctx, userID, familyID)
	}
	return nil
}

// RevokeAll 撤销某用户的全部刷新链，用于改密码与禁用账号。
// 用 SCAN 而不是 KEYS，避免在大库上阻塞 Redis。
// 只按 userID 匹配 family key，再逐个删掉集合里的 jti，不碰其他用户的链。
func (s *Service) RevokeAll(ctx context.Context, userID uint) error {
	families, err := s.scanKeys(ctx, keys.RefreshFamilyPattern(userID))
	if err != nil {
		return err
	}
	for _, familyKey := range families {
		members, err := s.rdb.SMembers(ctx, familyKey).Result()
		if err != nil {
			return fmt.Errorf("list family members: %w", err)
		}
		for _, jti := range members {
			if err := s.rdb.Del(ctx, keys.RefreshTokenKey(userID, jti)).Err(); err != nil {
				return fmt.Errorf("revoke refresh %s: %w", jti, err)
			}
		}
		if err := s.rdb.Del(ctx, familyKey).Err(); err != nil {
			return fmt.Errorf("delete family %s: %w", familyKey, err)
		}
	}
	return nil
}

// issueInFamily 签发一对 token 并登记到指定刷新链。
// 刷新时沿用原 familyID，同一台设备的所有 jti 因此能被一次撤销。
func (s *Service) issueInFamily(ctx context.Context, userID uint, familyID string) (Tokens, error) {
	jti, err := randomID()
	if err != nil {
		return Tokens{}, fmt.Errorf("generate jti: %w", err)
	}
	access, err := s.jwt.SignAccess(userID)
	if err != nil {
		return Tokens{}, fmt.Errorf("sign access token: %w", err)
	}
	refresh, err := s.jwt.SignRefresh(userID, jti, familyID)
	if err != nil {
		return Tokens{}, fmt.Errorf("sign refresh token: %w", err)
	}

	// 三步的顺序有意安排：先登记 jti，再挂到 family，最后续期。
	// 反过来的话，SAdd 成功而 Set 失败会留下「family 里有、登记表里没有」的票，
	// 下次刷新必被判成泄露。当前顺序最坏只是少一次重放检测。
	if err := s.rdb.Set(ctx, keys.RefreshTokenKey(userID, jti), "1", s.jwt.RefreshTTL()).Err(); err != nil {
		return Tokens{}, fmt.Errorf("register refresh token: %w", err)
	}
	familyKey := keys.RefreshFamilyKey(userID, familyID)
	if err := s.rdb.SAdd(ctx, familyKey, jti).Err(); err != nil {
		return Tokens{}, fmt.Errorf("register refresh family: %w", err)
	}
	// 每次刷新重置 family 的 TTL，让活跃用户不会因为首次登录的到期时间而被踢下线。
	if err := s.rdb.Expire(ctx, familyKey, s.jwt.RefreshTTL()).Err(); err != nil {
		return Tokens{}, fmt.Errorf("expire refresh family: %w", err)
	}

	return Tokens{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int(s.jwt.AccessTTL().Seconds()),
	}, nil
}

// revokeFamily 删除一条刷新链上的全部 jti 与 family 本身。
func (s *Service) revokeFamily(ctx context.Context, userID uint, familyID string) error {
	familyKey := keys.RefreshFamilyKey(userID, familyID)
	members, err := s.rdb.SMembers(ctx, familyKey).Result()
	if err != nil {
		return fmt.Errorf("list family members: %w", err)
	}
	for _, jti := range members {
		if err := s.rdb.Del(ctx, keys.RefreshTokenKey(userID, jti)).Err(); err != nil {
			return fmt.Errorf("revoke refresh %s: %w", jti, err)
		}
	}
	if err := s.rdb.Del(ctx, familyKey).Err(); err != nil {
		return fmt.Errorf("delete family: %w", err)
	}
	return nil
}

// scanKeys 分批遍历匹配 key。
// 每轮把游标传回 Redis，直到游标归零才算扫完一轮完整快照。
// 扫描期间的写入可能漏掉，但这里只用于下线与重放撤销，漏掉的票刷新时仍会被拒。
func (s *Service) scanKeys(ctx context.Context, pattern string) ([]string, error) {
	var (
		cursor uint64
		result []string
	)
	for {
		batch, next, err := s.rdb.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", pattern, err)
		}
		result = append(result, batch...)
		cursor = next
		if cursor == 0 {
			return result, nil
		}
	}
}

// randomID 生成 16 字节随机数的十六进制串，用作 jti 与 familyID。
// 必须用密码学随机，可预测的 jti 会让攻击者主动触发别人的重放撤销。
func randomID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// IsRedisError 判断错误是否来自 Redis 故障，供 handler 区分 401 与 503。
// domain 哨兵来自业务判定，其余都是依赖故障。
func IsRedisError(err error) bool {
	return err != nil && !errors.Is(err, domain.ErrInvalidRefresh) && !errors.Is(err, domain.ErrRefreshReused)
}
