package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDGeneratesAndPreserves(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(RequestID())
	engine.GET("/test", func(c *gin.Context) {
		c.String(http.StatusOK, c.GetString(requestIDKey))
	})

	tests := []struct {
		name       string
		header     string
		wantSame   bool
		wantLength int
	}{
		{name: "generated", header: "", wantSame: false, wantLength: 32},
		{name: "client provided", header: "req-abc_123", wantSame: true, wantLength: 11},
		{name: "invalid chars", header: "bad\nvalue", wantSame: false, wantLength: 32},
		{name: "too long", header: string(make([]byte, 65)), wantSame: false, wantLength: 32},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			if tt.header != "" {
				req.Header.Set(HeaderRequestID, tt.header)
			}
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)

			got := w.Body.String()
			if len(got) != tt.wantLength {
				t.Fatalf("request id = %q, want length %d", got, tt.wantLength)
			}
			if tt.wantSame && got != tt.header {
				t.Fatalf("request id = %q, want %q", got, tt.header)
			}
			if w.Header().Get(HeaderRequestID) != got {
				t.Fatalf("response header does not match context value")
			}
		})
	}
}
