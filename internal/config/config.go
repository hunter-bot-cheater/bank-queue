// Package config 负责读取配置并校验装配前的前置条件。
// 配置文件只描述默认值，密钥一类敏感信息由环境变量覆盖。
package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 是进程启动所需的全部配置。
// 字段按使用边界分组，router 从同一份实例里取依赖，不重复读文件。
// 新增分组时要同步补默认值、环境变量绑定与 validate 校验，否则配置会静默失效。
type Config struct {
	Server    ServerConfig    `mapstructure:"server"`
	Database  DatabaseConfig  `mapstructure:"database"`
	Redis     RedisConfig     `mapstructure:"redis"`
	JWT       JWTConfig       `mapstructure:"jwt"`
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
	WS        WSConfig        `mapstructure:"ws"`
	Queue     QueueConfig     `mapstructure:"queue"`
	Login     LoginConfig     `mapstructure:"login"`
	Register  RegisterConfig  `mapstructure:"register"`
}

// RegisterConfig 描述特殊角色注册所需的邀请口令。
// 普通客户不需要口令，VIP、柜员、管理员三种角色各有一串独立口令。
// 口令不设默认值：缺配置时启动直接失败，避免空口令把所有角色都开放出去。
type RegisterConfig struct {
	VIPCode    string `mapstructure:"vip_code"`
	TellerCode string `mapstructure:"teller_code"`
	AdminCode  string `mapstructure:"admin_code"`
}

// LoginConfig 描述登录失败锁定策略。
// 计数键存在 Redis 并按窗口自动过期，服务重启不会把锁定状态一起清掉。
type LoginConfig struct {
	MaxFailures int           `mapstructure:"max_failures"`
	LockWindow  time.Duration `mapstructure:"lock_window"`
}

// QueueConfig 描述排队容量与历史保留条数。
// 两条队列各自独立计算容量，历史按窗口分别保留。
type QueueConfig struct {
	Capacity     int `mapstructure:"capacity"`
	HistoryLimit int `mapstructure:"history_limit"`
}

// RedisConfig 描述 Redis 连接参数。
// refresh 登记、号序与限流桶共用这一个实例，教学阶段不需要拆库。
// pool_size 为 0 时走 go-redis 默认值，配置文件里显式给出便于调整。
type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
	PoolSize int    `mapstructure:"pool_size"`
}

// ServerConfig 描述 HTTP 服务监听地址与 Gin 模式。
// mode 取 debug、release 或 test，交给 gin.SetMode 使用。
type ServerConfig struct {
	Addr string `mapstructure:"addr"`
	Mode string `mapstructure:"mode"`
}

// DatabaseConfig 描述 MySQL 连接与连接池。
// DSN 带 parseTime 才能把 datetime 映射成 time.Time。
type DatabaseConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
}

// JWTConfig 描述签名密钥与两类 token 的有效期。
// refresh 必须比 access 长，否则短票续期没有意义。
type JWTConfig struct {
	Secret     string        `mapstructure:"secret"`
	AccessTTL  time.Duration `mapstructure:"access_ttl"`
	RefreshTTL time.Duration `mapstructure:"refresh_ttl"`
}

// RateLimitConfig 描述登录注册与刷新两类令牌桶的参数。
// refresh 桶单独设得宽一些，避免前端并发刷新被普通限流挡住。
// capacity 是瞬时突发上限，rate 是每秒补充的令牌数。
type RateLimitConfig struct {
	Capacity        int     `mapstructure:"capacity"`
	Rate            float64 `mapstructure:"rate"`
	RefreshCapacity int     `mapstructure:"refresh_capacity"`
	RefreshRate     float64 `mapstructure:"refresh_rate"`
}

// WSConfig 描述 WebSocket 握手的 Origin 白名单。
// 空列表在 P4 接入时按拒绝全部来源处理，避免误放行。
type WSConfig struct {
	Origins []string `mapstructure:"origins"`
}

// Load 从 config 目录读取配置并做启动前校验。
// 返回填充好默认值的 Config 与 error，调用方在 main 里处理失败。
// Viper 的 SetDefault 只填缺失键，Unmarshal 再把 map 里的值拷进结构体；
// 环境变量通过 AutomaticEnv 与 SetEnvKeyReplacer 参与覆盖。
func Load(path string) (Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	v.SetEnvPrefix("BANK_QUEUE")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	setDefaults(v)
	if err := bindEnv(v); err != nil {
		return Config{}, err
	}
	if err := v.ReadInConfig(); err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}

	// Unmarshal 按 mapstructure 标签把配置映射进结构体。
	// 时间字符串在这一步转成 time.Duration，后续代码只处理强类型字段。
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal config: %w", err)
	}
	if err := validate(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// setDefaults 给所有键准备兜底值。
// 这样配置文件删掉一行时服务仍能启动，行为由代码里的默认值决定。
// 敏感信息不在这里设默认值，缺失时由 validate 直接报错。
func setDefaults(v *viper.Viper) {
	v.SetDefault("server.addr", ":8080")
	v.SetDefault("server.mode", "debug")
	v.SetDefault("database.max_open_conns", 10)
	v.SetDefault("database.max_idle_conns", 5)
	v.SetDefault("database.conn_max_lifetime", 30*time.Minute)
	v.SetDefault("redis.addr", "127.0.0.1:6379")
	v.SetDefault("redis.db", 1)
	v.SetDefault("redis.pool_size", 20)
	v.SetDefault("jwt.access_ttl", 15*time.Minute)
	v.SetDefault("jwt.refresh_ttl", 7*24*time.Hour)
	v.SetDefault("rate_limit.capacity", 20)
	v.SetDefault("rate_limit.rate", 5.0)
	v.SetDefault("rate_limit.refresh_capacity", 60)
	v.SetDefault("rate_limit.refresh_rate", 10.0)
	v.SetDefault("queue.capacity", 100)
	v.SetDefault("queue.history_limit", 10)
	v.SetDefault("login.max_failures", 10)
	v.SetDefault("login.lock_window", 15*time.Minute)
}

// bindEnv 显式绑定需要覆盖的键。
// 返回 error 表示绑定失败，通常由空键名或非法字符引起。
// Viper 的 AutomaticEnv 对 Unmarshal 不总是生效，显式绑定后环境变量才会稳定覆盖配置文件。
func bindEnv(v *viper.Viper) error {
	// 只绑定会被环境变量覆盖的键。
	// 配置结构里新增字段时，需要同步加到这里，否则环境变量静默失效。
	keys := []string{
		"server.addr",
		"server.mode",
		"database.dsn",
		"redis.addr",
		"redis.password",
		"jwt.secret",
		"jwt.access_ttl",
		"jwt.refresh_ttl",
		"register.vip_code",
		"register.teller_code",
		"register.admin_code",
	}
	for _, key := range keys {
		if err := v.BindEnv(key); err != nil {
			return fmt.Errorf("bind env %s: %w", key, err)
		}
	}
	return nil
}

// validate 拦截最容易在运行时才暴露的配置错误。
// 返回第一条错误，调用方据此定位配置项，不需要聚合全部问题。
// 密钥长度与 ttl 顺序都在这里检查，装配期失败比半夜返回 401 好排查。
func validate(cfg Config) error {
	if cfg.Database.DSN == "" {
		return errors.New("database.dsn is required")
	}
	if cfg.Redis.Addr == "" {
		return errors.New("redis.addr is required")
	}
	// 密钥长度下限挡住开发时随手填 short 这类值。
	// 长度检查只保证不是明显弱配置，不替代生产环境的密钥管理。
	// 报错里直接带上生成命令，避免使用者去翻文档。
	if cfg.JWT.Secret == "" {
		return errors.New("jwt.secret is required, generate one with: openssl rand -base64 48")
	}
	if len(cfg.JWT.Secret) < 32 {
		return fmt.Errorf("jwt.secret must be at least 32 bytes, got %d, generate one with: openssl rand -base64 48", len(cfg.JWT.Secret))
	}
	if cfg.JWT.AccessTTL < time.Minute {
		return errors.New("jwt.access_ttl must be at least 1 minute")
	}
	if cfg.JWT.RefreshTTL <= cfg.JWT.AccessTTL {
		return errors.New("jwt.refresh_ttl must be longer than access_ttl")
	}

	// 三个邀请口令都必须配置且不短于 12 位。
	// 空口令等于把柜员与管理员注册直接开放，拦在启动期比上线后被扫到好。
	// 报错里带生成命令，和 jwt.secret 的处理保持一致。
	codes := []struct {
		name string
		code string
	}{
		{name: "register.vip_code", code: cfg.Register.VIPCode},
		{name: "register.teller_code", code: cfg.Register.TellerCode},
		{name: "register.admin_code", code: cfg.Register.AdminCode},
	}
	for _, item := range codes {
		if len(item.code) < 12 {
			return fmt.Errorf("%s must be at least 12 characters, generate one with: openssl rand -base64 12", item.name)
		}
	}
	if cfg.RateLimit.Capacity <= 0 || cfg.RateLimit.Rate <= 0 {
		return errors.New("rate_limit.capacity and rate must be positive")
	}
	if cfg.RateLimit.RefreshCapacity <= 0 || cfg.RateLimit.RefreshRate <= 0 {
		return errors.New("rate_limit.refresh_capacity and refresh_rate must be positive")
	}
	if cfg.Queue.Capacity <= 0 || cfg.Queue.HistoryLimit <= 0 {
		return errors.New("queue.capacity and queue.history_limit must be positive")
	}
	if cfg.Login.MaxFailures <= 0 || cfg.Login.LockWindow <= 0 {
		return errors.New("login.max_failures and login.lock_window must be positive")
	}
	return nil
}
