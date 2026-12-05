package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/testutil"
)

func TestRateLimitRejectsExcessRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rdb := testutil.NewRedis(t)
	handler, err := RateLimit(rdb, RateLimitConfig{Capacity: 1, Rate: 0.01, Bucket: "auth"})
	if err != nil {
		t.Fatalf("RateLimit() error = %v", err)
	}

	engine := gin.New()
	engine.GET("/test", handler, func(c *gin.Context) { c.Status(http.StatusOK) })

	first := performRateRequest(engine, "192.0.2.1:1234")
	second := performRateRequest(engine, "192.0.2.1:1235")
	other := performRateRequest(engine, "192.0.2.2:1236")

	if first != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first)
	}
	if second != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", second)
	}
	if other != http.StatusOK {
		t.Fatalf("other ip status = %d, want 200", other)
	}
}

func TestRateLimitRejectsInvalidConfig(t *testing.T) {
	configs := []RateLimitConfig{
		{Capacity: 0, Rate: 1, Bucket: "auth"},
		{Capacity: 1, Rate: 0, Bucket: "auth"},
		{Capacity: 1, Rate: 1, Bucket: ""},
	}
	for _, cfg := range configs {
		if _, err := RateLimit(testutil.NewRedis(t), cfg); err == nil {
			t.Fatalf("RateLimit(%+v) accepted invalid config", cfg)
		}
	}
}

func performRateRequest(engine *gin.Engine, remoteAddr string) int {
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = remoteAddr
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w.Code
}
