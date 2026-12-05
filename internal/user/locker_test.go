package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"bank-queue/internal/domain"
	"bank-queue/internal/testutil"
)

func TestRedisLoginLocker(t *testing.T) {
	rdb := testutil.NewRedis(t)
	locker := NewLoginLocker(rdb)
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		count, err := locker.RecordFailure(ctx, "alice", time.Minute)
		if err != nil || count != i {
			t.Fatalf("RecordFailure() = %d, %v, want %d", count, err, i)
		}
	}
	failures, err := locker.Failures(ctx, "alice")
	if err != nil || failures != 3 {
		t.Fatalf("Failures() = %d, %v, want 3", failures, err)
	}
	if err := locker.Clear(ctx, "alice"); err != nil {
		t.Fatalf("Clear() error = %v", err)
	}
	failures, err = locker.Failures(ctx, "alice")
	if err != nil || failures != 0 {
		t.Fatalf("Failures() after clear = %d, %v, want 0", failures, err)
	}
}

func TestLoginLockout(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword() error = %v", err)
	}
	repo := newFakeRepository()
	repo.seed("alice_01", string(hash), domain.StatusActive)
	locker := NewLoginLocker(testutil.NewRedis(t))
	service := NewServiceWithLock(repo, locker, LoginPolicy{MaxFailures: 2, LockWindow: time.Minute})

	// 第一次失败计数 1，第二次失败计数 2，第三次直接锁定。
	for i := 0; i < 2; i++ {
		if _, err := service.Login(t.Context(), LoginRequest{Username: "alice_01", Password: "wrongpass"}); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("Login(fail %d) error = %v, want ErrInvalidCredentials", i, err)
		}
	}
	if _, err := service.Login(t.Context(), LoginRequest{Username: "alice_01", Password: "password123"}); !errors.Is(err, domain.ErrUserLocked) {
		t.Fatalf("Login(locked) error = %v, want ErrUserLocked", err)
	}

	// 清空计数后密码正确就能登录。
	if err := locker.Clear(t.Context(), "alice_01"); err != nil {
		t.Fatalf("Clear() error = %v", err)
	}
	user, err := service.Login(t.Context(), LoginRequest{Username: "alice_01", Password: "password123"})
	if err != nil || user == nil {
		t.Fatalf("Login(after clear) = %+v, %v", user, err)
	}
}

// TestLockKeyIsCaseInsensitive 验证换大小写不能绕过登录锁定。
// MySQL 默认排序规则不区分大小写，Admin 与 admin 是同一个账号，
// 计数 key 若按原始大小写拼，攻击者只要改一个字母就能拿到全新计数器。
func TestLockKeyIsCaseInsensitive(t *testing.T) {
	rdb := testutil.NewRedis(t)
	locker := NewLoginLocker(rdb)
	ctx := context.Background()

	if _, err := locker.RecordFailure(ctx, "Alice", time.Minute); err != nil {
		t.Fatalf("RecordFailure() error = %v", err)
	}

	failures, err := locker.Failures(ctx, "alice")
	if err != nil {
		t.Fatalf("Failures() error = %v", err)
	}
	if failures != 1 {
		t.Fatalf("Failures(alice) = %d, want 1", failures)
	}

	upper, err := locker.Failures(ctx, "ALICE")
	if err != nil {
		t.Fatalf("Failures() error = %v", err)
	}
	if upper != 1 {
		t.Fatalf("Failures(ALICE) = %d, want 1", upper)
	}
}
