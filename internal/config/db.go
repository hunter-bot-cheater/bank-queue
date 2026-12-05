package config

import (
	"fmt"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// InitDB 建立 MySQL 连接并配置连接池。
// gorm.Open 是懒连接，真正能反映可用性的动作是PingContext。
// TranslateError 把驱动错误映射为 gorm.ErrDuplicatedKey，业务层无需认识 MySQL 错误码。
func InitDB(cfg DatabaseConfig) (*gorm.DB, error) {
	// 日志级别设为 Warn，慢查询与错误仍会输出，普通 SQL 不刷屏。
	// 连接池参数来自配置，下面的兜底值保证配置删掉一行也能启动。
	db, err := gorm.Open(mysql.Open(cfg.DSN), &gorm.Config{
		TranslateError: true,
		Logger:         gormlogger.Default.LogMode(gormlogger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}

	// 拿到底层 *sql.DB 才能设置连接池参数。
	// GORM 的 DB() 只是取指针，不会额外建连。
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql db: %w", err)
	}

	// 三个参数都必须为正数，非正数会被 database/sql 当成「无限制」，
	// 在教学项目里容易把连接数打满，所以这里统一回落到默认值。
	maxOpen := cfg.MaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 10
	}
	maxIdle := cfg.MaxIdleConns
	if maxIdle <= 0 {
		maxIdle = 5
	}
	lifetime := cfg.ConnMaxLifetime
	if lifetime <= 0 {
		lifetime = 30 * time.Minute
	}

	// 连接生命周期略短于中间件侧的连接回收时间，
	// 避免连接被 MySQL 或网络设备先断开后仍留在池里。
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxLifetime(lifetime)
	return db, nil
}
