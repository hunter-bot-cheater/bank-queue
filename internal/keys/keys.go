// Package keys 集中定义 Redis key 的拼法。
// refresh 登记、刷新链与限流桶会被多个模块读写，key 格式放在一处避免各写各的。
package keys

import (
	"strconv"
	"strings"
)

// key 统一带版本号。结构变化时切到 v2，旧 key 靠 TTL 自然回收。
// 所有拼接都用冒号分隔，方便在 redis-cli 里按前缀扫描排查。
const (
	refreshTokenPrefix  = "auth:refresh:v1:"
	refreshFamilyPrefix = "auth:family:v1:"
	rateLimitPrefix     = "ratelimit:v1:"
	loginFailPrefix     = "auth:loginfail:v1:"
)

// RefreshTokenKey 返回某个 jti 的登记 key。
// 值为 "1"，TTL 与 refresh token 一致。刷新时 DEL 成功才算首次使用。
func RefreshTokenKey(userID uint, jti string) string {
	return refreshTokenPrefix + strconv.FormatUint(uint64(userID), 10) + ":" + jti
}

// RefreshFamilyKey 返回一次登录对应的刷新链 key。
// 集合里只保留当前有效的 jti，撤销时逐个取出删除。
func RefreshFamilyKey(userID uint, familyID string) string {
	return refreshFamilyPrefix + strconv.FormatUint(uint64(userID), 10) + ":" + familyID
}

// RefreshFamilyPattern 返回某用户全部刷新链的匹配模式。
// 改密码或禁用账号时用 SCAN 找到后统一撤销。
func RefreshFamilyPattern(userID uint) string {
	return refreshFamilyPrefix + strconv.FormatUint(uint64(userID), 10) + ":*"
}

// LoginFailKey 返回某账号的登录失败计数 key。
// 用户名统一转小写：MySQL 默认排序规则不区分大小写，Admin 与 admin 是同一个账号，
// 若按原始大小写分别计数，攻击者只要换大小写就能绕过登录锁定。
func LoginFailKey(username string) string {
	return loginFailPrefix + strings.ToLower(username)
}

// RateLimitKey 返回某个限流桶的 key。
// bucket 区分通用桶与 refresh 桶，同一 IP 在两类操作上互不占额度。
func RateLimitKey(bucket, ip string) string {
	return rateLimitPrefix + bucket + ":ip:" + ip
}
