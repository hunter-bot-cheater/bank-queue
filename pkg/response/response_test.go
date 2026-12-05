package response

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
)

func TestDomainErrorMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   int
	}{
		{name: "invalid input", err: domain.ErrInvalidInput, wantStatus: http.StatusBadRequest, wantCode: CodeInvalidInput},
		{name: "invalid credentials", err: domain.ErrInvalidCredentials, wantStatus: http.StatusUnauthorized, wantCode: CodeUnauthorized},
		{name: "username taken", err: domain.ErrUsernameTaken, wantStatus: http.StatusConflict, wantCode: CodeConflict},
		{name: "user disabled", err: domain.ErrUserDisabled, wantStatus: http.StatusForbidden, wantCode: CodeForbidden},
		{name: "wrapped error", err: fmt.Errorf("login: %w", domain.ErrInvalidCredentials), wantStatus: http.StatusUnauthorized, wantCode: CodeUnauthorized},
		{name: "unknown error", err: fmt.Errorf("db timeout"), wantStatus: http.StatusInternalServerError, wantCode: CodeInternal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := gin.New()
			engine.GET("/fail", func(c *gin.Context) {
				DomainError(c, tt.err)
			})
			req := httptest.NewRequest(http.MethodGet, "/fail", nil)
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			var body Envelope
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if body.Code != tt.wantCode || body.ErrorCode == "" {
				t.Fatalf("unexpected body: %+v", body)
			}
		})
	}
}
