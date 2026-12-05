package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/httputil"
	"bank-queue/pkg/jwt"
)

func TestJWTAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	manager := newTestManager(t)
	token, err := manager.SignAccess(9)
	if err != nil {
		t.Fatalf("SignAccess() error = %v", err)
	}

	tests := []struct {
		name       string
		authHeader string
		wantStatus int
		wantUserID uint
	}{
		{name: "missing token", authHeader: "", wantStatus: http.StatusUnauthorized, wantUserID: 0},
		{name: "bad scheme", authHeader: "Basic " + token, wantStatus: http.StatusUnauthorized, wantUserID: 0},
		{name: "bad token", authHeader: "Bearer broken", wantStatus: http.StatusUnauthorized, wantUserID: 0},
		{name: "valid token", authHeader: "Bearer " + token, wantStatus: http.StatusOK, wantUserID: 9},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := gin.New()
			engine.GET("/protected", JWTAuth(manager), func(c *gin.Context) {
				c.String(http.StatusOK, strconv.FormatUint(uint64(httputil.CurrentUserID(c)), 10))
			})

			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			if w.Body.String() != strconv.FormatUint(uint64(tt.wantUserID), 10) {
				t.Fatalf("userID = %s, want %d", w.Body.String(), tt.wantUserID)
			}
		})
	}
}

func newTestManager(t *testing.T) *jwt.Manager {
	t.Helper()
	manager, err := jwt.NewManager("secret-with-enough-bytes-1234567", 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	return manager
}
