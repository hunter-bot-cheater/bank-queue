package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"bank-queue/internal/domain"
	"bank-queue/internal/testutil"
	"bank-queue/pkg/jwt"
)

func TestIssueAndRefresh(t *testing.T) {
	service := newTestService(t)
	ctx := context.Background()

	first, err := service.Issue(ctx, 7)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if first.AccessToken == "" || first.RefreshToken == "" || first.ExpiresIn != 900 {
		t.Fatalf("unexpected tokens: %+v", first)
	}

	accessID, err := service.jwt.ParseAccess(first.AccessToken)
	if err != nil || accessID != 7 {
		t.Fatalf("ParseAccess() = %d, %v", accessID, err)
	}

	second, err := service.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("Refresh() returned the same refresh token")
	}

	// 新票能继续刷新，说明旧票已经被摘掉且 family 仍然有效。
	if _, err := service.Refresh(ctx, second.RefreshToken); err != nil {
		t.Fatalf("refresh new token: %v", err)
	}
}

func TestRefreshReuseRevokesFamily(t *testing.T) {
	service := newTestService(t)
	ctx := context.Background()

	first, err := service.Issue(ctx, 7)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	second, err := service.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}

	// 同一张旧票第二次出现即视为泄露。
	if _, err := service.Refresh(ctx, first.RefreshToken); !errors.Is(err, domain.ErrRefreshReused) {
		t.Fatalf("Refresh(reused) error = %v, want ErrRefreshReused", err)
	}
	// 链已撤销，连刚签发的那张新票也用不了。
	if _, err := service.Refresh(ctx, second.RefreshToken); !errors.Is(err, domain.ErrInvalidRefresh) {
		t.Fatalf("Refresh(revoked) error = %v, want ErrInvalidRefresh", err)
	}
}

func TestRevokeAndRevokeAll(t *testing.T) {
	service := newTestService(t)
	ctx := context.Background()

	first, err := service.Issue(ctx, 7)
	if err != nil {
		t.Fatalf("Issue(first) error = %v", err)
	}
	second, err := service.Issue(ctx, 7)
	if err != nil {
		t.Fatalf("Issue(second) error = %v", err)
	}

	if err := service.Revoke(ctx, first.RefreshToken); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	if _, err := service.Refresh(ctx, first.RefreshToken); !errors.Is(err, domain.ErrInvalidRefresh) {
		t.Fatalf("Refresh(revoked) error = %v, want ErrInvalidRefresh", err)
	}
	// 登出只影响一条链，另一台设备照常在线。
	if _, err := service.Refresh(ctx, second.RefreshToken); err != nil {
		t.Fatalf("Refresh(other device) error = %v", err)
	}

	if err := service.RevokeAll(ctx, 7); err != nil {
		t.Fatalf("RevokeAll() error = %v", err)
	}
	if _, err := service.Refresh(ctx, second.RefreshToken); !errors.Is(err, domain.ErrInvalidRefresh) {
		t.Fatalf("Refresh(after RevokeAll) error = %v, want ErrInvalidRefresh", err)
	}
}

func TestRefreshRejectsInvalidToken(t *testing.T) {
	service := newTestService(t)

	_, err := service.Refresh(context.Background(), "broken.token.here")
	if !errors.Is(err, domain.ErrInvalidRefresh) {
		t.Fatalf("Refresh(broken) error = %v, want ErrInvalidRefresh", err)
	}
}

func TestRevokeIgnoresInvalidToken(t *testing.T) {
	service := newTestService(t)

	if err := service.Revoke(context.Background(), "broken.token.here"); err != nil {
		t.Fatalf("Revoke(broken) error = %v, want nil", err)
	}
}

func TestTokenTypesCannotBeMixed(t *testing.T) {
	service := newTestService(t)
	tokens, err := service.Issue(t.Context(), 7)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	// refresh 带同样的 userID 与签名，只有 token_type 不同。
	// 类型校验一旦漏掉，长效票就能直接当 access 用满 7 天。
	if _, err := service.jwt.ParseAccess(tokens.RefreshToken); err == nil {
		t.Fatal("ParseAccess() accepted a refresh token")
	}
	if _, err := service.Refresh(t.Context(), tokens.AccessToken); !errors.Is(err, domain.ErrInvalidRefresh) {
		t.Fatalf("Refresh(access) error = %v, want ErrInvalidRefresh", err)
	}
}

func TestRefreshDoesNotDegradeWhenRedisDown(t *testing.T) {
	server, err := miniredis.Run()
	if err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := rdb.Close(); err != nil {
			t.Logf("close client: %v", err)
		}
	})

	manager, err := jwt.NewManager("secret-with-enough-bytes-1234567", 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	service := NewService(manager, rdb)
	tokens, err := service.Issue(t.Context(), 7)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	server.Close()
	_, err = service.Refresh(t.Context(), tokens.RefreshToken)
	if err == nil {
		t.Fatal("Refresh() succeeded with Redis down")
	}
	if errors.Is(err, domain.ErrInvalidRefresh) || errors.Is(err, domain.ErrRefreshReused) {
		t.Fatalf("Refresh() returned a business error %v, want dependency failure", err)
	}
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	manager, err := jwt.NewManager("secret-with-enough-bytes-1234567", 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	return NewService(manager, testutil.NewRedis(t))
}
