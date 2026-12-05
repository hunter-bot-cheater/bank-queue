package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/internal/httputil"
)

type stubLookup struct {
	role   string
	status string
	found  bool
	err    error
}

func (s stubLookup) Lookup(_ context.Context, _ uint) (string, string, bool, error) {
	return s.role, s.status, s.found, s.err
}

func TestLoadUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		lookup     stubLookup
		wantStatus int
		wantRole   string
	}{
		{
			name:       "active teller",
			lookup:     stubLookup{role: domain.RoleTeller, status: domain.StatusActive, found: true},
			wantStatus: http.StatusOK,
			wantRole:   domain.RoleTeller,
		},
		{
			name:       "disabled user",
			lookup:     stubLookup{role: domain.RoleNormal, status: domain.StatusDisabled, found: true},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "missing user",
			lookup:     stubLookup{},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "lookup failure",
			lookup:     stubLookup{err: errors.New("db down")},
			wantStatus: http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := gin.New()
			engine.GET("/test", LoadUser(tt.lookup), func(c *gin.Context) {
				c.String(http.StatusOK, httputil.CurrentRole(c))
			})

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK && w.Body.String() != tt.wantRole {
				t.Fatalf("role = %s, want %s", w.Body.String(), tt.wantRole)
			}
		})
	}
}

func TestRequireRoles(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		role       string
		allowed    []string
		wantStatus int
	}{
		{name: "admin allowed", role: domain.RoleAdmin, allowed: []string{domain.RoleTeller, domain.RoleAdmin}, wantStatus: http.StatusOK},
		{name: "normal denied", role: domain.RoleNormal, allowed: []string{domain.RoleTeller, domain.RoleAdmin}, wantStatus: http.StatusForbidden},
		{name: "no role denied", role: "", allowed: []string{domain.RoleAdmin}, wantStatus: http.StatusForbidden},
		{name: "empty allow list denied", role: domain.RoleAdmin, allowed: nil, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := gin.New()
			engine.GET("/test", func(c *gin.Context) {
				httputil.SetRole(c, tt.role)
				c.Next()
			}, RequireRoles(tt.allowed...), func(c *gin.Context) {
				c.Status(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}
