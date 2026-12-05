package queue

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"bank-queue/internal/model"
)

// openTestDB 用 TEST_MYSQL_DSN 连真实 MySQL，未设置时跳过。
// 这是唯一需要外部数据库的用例，默认不跑，CI 里由 service 容器提供。
func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN 未设置，跳过 MySQL 集成测试")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		TranslateError: true,
		Logger:         gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	if err := db.AutoMigrate(&model.Ticket{}, &model.Window{}, &model.WindowLog{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	// 每次运行前清空号票表，避免上次残留数据影响唯一索引断言。
	if err := db.Where("1 = 1").Delete(&model.Ticket{}).Error; err != nil {
		t.Fatalf("clean tickets: %v", err)
	}
	return db
}

// TestTicketUniqueIndexAllowsSameSeqAcrossKinds 验证普通号与 VIP 号互不冲突。
// 两者都从 1 开始计数，如果唯一索引漏了 kind，第二天就会在 A0001 上撞车。
func TestTicketUniqueIndexAllowsSameSeqAcrossKinds(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)
	ctx := context.Background()
	now := time.Now()

	normal := &model.Ticket{
		TicketNo:     "A0001",
		Kind:         model.TicketNormal,
		Seq:          1,
		BusinessDate: "2026-12-04",
		UserID:       1,
		RequestID:    "req-normal",
		Status:       model.TicketWaiting,
		CreatedAt:    now,
	}
	vip := &model.Ticket{
		TicketNo:     "V0001",
		Kind:         model.TicketVIP,
		Seq:          1,
		BusinessDate: "2026-12-04",
		UserID:       2,
		RequestID:    "req-vip",
		Status:       model.TicketWaiting,
		CreatedAt:    now,
	}
	if err := store.CreateTicket(ctx, normal); err != nil {
		t.Fatalf("create normal ticket: %v", err)
	}
	if err := store.CreateTicket(ctx, vip); err != nil {
		t.Fatalf("create vip ticket: %v", err)
	}
}

// TestTicketUniqueIndexRejectsDuplicateSeq 验证同一天同种类的重复序号会被拒绝。
// 这是 Redis 号序失效时的最后一道防线。
func TestTicketUniqueIndexRejectsDuplicateSeq(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)
	ctx := context.Background()
	now := time.Now()

	first := &model.Ticket{
		TicketNo: "A0002", Kind: model.TicketNormal, Seq: 2,
		BusinessDate: "2026-12-05", UserID: 3, RequestID: "req-a",
		Status: model.TicketWaiting, CreatedAt: now,
	}
	second := &model.Ticket{
		TicketNo: "A0002", Kind: model.TicketNormal, Seq: 2,
		BusinessDate: "2026-12-05", UserID: 4, RequestID: "req-b",
		Status: model.TicketWaiting, CreatedAt: now,
	}
	if err := store.CreateTicket(ctx, first); err != nil {
		t.Fatalf("create first ticket: %v", err)
	}
	if err := store.CreateTicket(ctx, second); !errors.Is(err, gorm.ErrDuplicatedKey) {
		t.Fatalf("duplicate seq error = %v, want ErrDuplicatedKey", err)
	}
}

// TestTicketNoRepeatsAcrossBusinessDays 验证 A0001 可以在不同日期重复出现。
// 展示编号按天重置，ticket_no 上不能有全局唯一索引。
func TestTicketNoRepeatsAcrossBusinessDays(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)
	ctx := context.Background()
	now := time.Now()

	day1 := &model.Ticket{
		TicketNo: "A0001", Kind: model.TicketNormal, Seq: 1,
		BusinessDate: "2026-12-06", UserID: 5, RequestID: "req-day1",
		Status: model.TicketWaiting, CreatedAt: now,
	}
	day2 := &model.Ticket{
		TicketNo: "A0001", Kind: model.TicketNormal, Seq: 1,
		BusinessDate: "2026-12-07", UserID: 6, RequestID: "req-day2",
		Status: model.TicketWaiting, CreatedAt: now,
	}
	if err := store.CreateTicket(ctx, day1); err != nil {
		t.Fatalf("create day1 ticket: %v", err)
	}
	if err := store.CreateTicket(ctx, day2); err != nil {
		t.Fatalf("create day2 ticket: %v", err)
	}
}

// TestSameUserSameRequestIsIdempotent 验证幂等索引按用户隔离。
// 不同用户使用相同 request_id 时不该互相挡住。
func TestSameUserSameRequestIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)
	ctx := context.Background()
	now := time.Now()

	first := &model.Ticket{
		TicketNo: "A0010", Kind: model.TicketNormal, Seq: 10,
		BusinessDate: "2026-12-08", UserID: 7, RequestID: "shared",
		Status: model.TicketWaiting, CreatedAt: now,
	}
	if err := store.CreateTicket(ctx, first); err != nil {
		t.Fatalf("create first ticket: %v", err)
	}

	// 同一用户同一 request_id 重试必须被唯一索引拦下，交给服务层按幂等返回原票。
	retry := &model.Ticket{
		TicketNo: "A0011", Kind: model.TicketNormal, Seq: 11,
		BusinessDate: "2026-12-08", UserID: 7, RequestID: "shared",
		Status: model.TicketWaiting, CreatedAt: now,
	}
	if err := store.CreateTicket(ctx, retry); !errors.Is(err, gorm.ErrDuplicatedKey) {
		t.Fatalf("retry error = %v, want ErrDuplicatedKey", err)
	}

	// 换一个用户用同一个 request_id 应当成功，说明索引包含 user_id。
	other := &model.Ticket{
		TicketNo: "A0012", Kind: model.TicketNormal, Seq: 12,
		BusinessDate: "2026-12-08", UserID: 8, RequestID: "shared",
		Status: model.TicketWaiting, CreatedAt: now,
	}
	if err := store.CreateTicket(ctx, other); err != nil {
		t.Fatalf("create other user ticket: %v", err)
	}
}
