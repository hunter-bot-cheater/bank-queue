package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	path := writeConfig(t, validConfigYAML)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Database.DSN == "" {
		t.Fatal("Load() returned empty DSN")
	}
	if cfg.JWT.AccessTTL != 15*time.Minute {
		t.Fatalf("AccessTTL = %s, want 15m", cfg.JWT.AccessTTL)
	}
	if cfg.JWT.RefreshTTL != 7*24*time.Hour {
		t.Fatalf("RefreshTTL = %s, want 168h", cfg.JWT.RefreshTTL)
	}
}

func TestLoadEnvOverride(t *testing.T) {
	path := writeConfig(t, validConfigYAML)
	t.Setenv("BANK_QUEUE_DATABASE_DSN", "env:dsn@tcp(127.0.0.1:3306)/env_db")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Database.DSN != "env:dsn@tcp(127.0.0.1:3306)/env_db" {
		t.Fatalf("DSN = %s, want env override", cfg.Database.DSN)
	}
}

func TestLoadRedisEnvOverride(t *testing.T) {
	path := writeConfig(t, validConfigYAML)
	t.Setenv("BANK_QUEUE_REDIS_ADDR", "redis.example:6380")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Redis.Addr != "redis.example:6380" {
		t.Fatalf("Redis.Addr = %s, want env override", cfg.Redis.Addr)
	}
	if cfg.Redis.PoolSize != 20 {
		t.Fatalf("Redis.PoolSize = %d, want default 20", cfg.Redis.PoolSize)
	}
}

func TestLoadRejectsEmptyRedisAddr(t *testing.T) {
	path := writeConfig(t, emptyRedisAddrYAML)

	if _, err := Load(path); err == nil {
		t.Fatal("Load() accepted empty redis.addr")
	}
}

func TestLoadRejectsShortSecret(t *testing.T) {
	path := writeConfig(t, shortSecretYAML)

	if _, err := Load(path); err == nil {
		t.Fatal("Load() accepted short JWT secret")
	}
}

// TestLoadRejectsShortInviteCode 保证邀请口令不会以弱值启动。
// 口令留空等于开放管理员注册，这里只替换其中一项，确认校验按字段报错。
func TestLoadRejectsShortInviteCode(t *testing.T) {
	content := strings.Replace(validConfigYAML, `vip_code: "vip-code-123456"`, `vip_code: "short"`, 1)
	path := writeConfig(t, content)

	if _, err := Load(path); err == nil {
		t.Fatal("Load() accepted short register.vip_code")
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}

const validConfigYAML = `
server:
  addr: ":8080"
database:
  dsn: "root:root@tcp(127.0.0.1:3306)/bank_queue?parseTime=true"
jwt:
  secret: "secret-with-enough-bytes-1234567"
  access_ttl: 15m
  refresh_ttl: 168h
redis:
  addr: "127.0.0.1:6379"
rate_limit:
  capacity: 20
  rate: 5
  refresh_capacity: 60
  refresh_rate: 10
register:
  vip_code: "vip-code-123456"
  teller_code: "teller-code-123456"
  admin_code: "admin-code-123456"
`

const emptyRedisAddrYAML = `
database:
  dsn: "root:root@tcp(127.0.0.1:3306)/bank_queue"
redis:
  addr: ""
jwt:
  secret: "secret-with-enough-bytes-1234567"
  access_ttl: 15m
  refresh_ttl: 168h
register:
  vip_code: "vip-code-123456"
  teller_code: "teller-code-123456"
  admin_code: "admin-code-123456"
`

const shortSecretYAML = `
database:
  dsn: "root:root@tcp(127.0.0.1:3306)/bank_queue"
jwt:
  secret: "short"
  access_ttl: 15m
  refresh_ttl: 168h
register:
  vip_code: "vip-code-123456"
  teller_code: "teller-code-123456"
  admin_code: "admin-code-123456"
`
