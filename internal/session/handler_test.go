package session

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRefreshHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := newTestService(t)
	tokens, err := service.Issue(t.Context(), 7)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	h := NewHandler(service)

	resp := perform(t, h.Refresh, `{"refresh_token":"`+tokens.RefreshToken+`"}`)
	if resp.Code != http.StatusOK {
		t.Fatalf("Refresh() status = %d, want 200", resp.Code)
	}
	var body struct {
		Code int    `json:"code"`
		Data Tokens `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body.Code != 0 || body.Data.RefreshToken == "" {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestRefreshHandlerRejectsBadBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(newTestService(t))

	for _, body := range []string{`{}`, `not json`} {
		if resp := perform(t, h.Refresh, body); resp.Code != http.StatusBadRequest {
			t.Fatalf("Refresh(%s) status = %d, want 400", body, resp.Code)
		}
	}
}

func TestLogoutHandlerIsIdempotent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := newTestService(t)
	tokens, err := service.Issue(t.Context(), 7)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	h := NewHandler(service)

	body := `{"refresh_token":"` + tokens.RefreshToken + `"}`
	if resp := perform(t, h.Logout, body); resp.Code != http.StatusOK {
		t.Fatalf("first Logout() status = %d, want 200", resp.Code)
	}
	if resp := perform(t, h.Logout, body); resp.Code != http.StatusOK {
		t.Fatalf("second Logout() status = %d, want 200", resp.Code)
	}
}

func perform(t *testing.T, handler gin.HandlerFunc, body string) *httptest.ResponseRecorder {
	t.Helper()
	engine := gin.New()
	engine.POST("/test", handler)

	req := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}
