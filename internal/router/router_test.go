package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"bank-queue/internal/config"
	"bank-queue/internal/queue"
	"bank-queue/internal/realtime"
	"bank-queue/internal/testutil"
	"bank-queue/pkg/jwt"
)

func TestNewRequiresDependencies(t *testing.T) {
	if _, err := New(Deps{}); err == nil {
		t.Fatal("New() accepted missing database")
	}
}

func TestFallbackAndProtectedRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	manager, err := jwt.NewManager("secret-with-enough-bytes-1234567", 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	engine, err := newTestEngine(t, manager)
	if err != nil {
		t.Fatalf("newTestEngine() error = %v", err)
	}

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
	}{
		{name: "unknown route", method: http.MethodGet, path: "/api/unknown", wantStatus: http.StatusNotFound},
		{name: "protected without token", method: http.MethodGet, path: "/api/users/me", wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

// newTestEngine 构造带内存排队服务的路由，避免测试依赖真实 MySQL。
func newTestEngine(t *testing.T, manager *jwt.Manager) (*gin.Engine, error) {
	t.Helper()
	store := queue.NewMemoryStore()
	service, err := queue.NewService(
		queue.ServiceConfig{Capacity: 10, HistoryLimit: 10},
		queue.NewClock(),
		store,
		&stubSequencer{},
		nil,
	)
	if err != nil {
		return nil, err
	}
	// 这里不调用 Restore：测试用的是空 gorm.DB 占位，查询会失败。
	// 路由测试只关心 404 与 401 这类不触库的分支，窗口状态由 queue 包自己的用例覆盖。
	return New(Deps{
		DB:           &gorm.DB{},
		Redis:        testutil.NewRedis(t),
		JWT:          manager,
		RateLimit:    config.RateLimitConfig{Capacity: 20, Rate: 5, RefreshCapacity: 60, RefreshRate: 10},
		QueueService: service,
		Login:        config.LoginConfig{MaxFailures: 10, LockWindow: time.Minute},
		Hub:          realtime.NewHub(),
	})
}

// stubSequencer 返回固定序号，路由测试不涉及 Redis 号序。
type stubSequencer struct{}

// Next 返回固定序号 1。
func (stubSequencer) Next(context.Context, string, string) (int, error) {
	return 1, nil
}
