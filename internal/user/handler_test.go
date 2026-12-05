package user

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/internal/session"
	"bank-queue/internal/testutil"
	"bank-queue/pkg/jwt"
)

func TestRegisterHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTestHandler(t)

	body := `{"username":"alice_01","password":"password123"}`
	w := performRequest(t, h.Register, http.MethodPost, "/api/register", body)
	if w.Code != http.StatusOK {
		t.Fatalf("Register() status = %d, want 200", w.Code)
	}

	var resp struct {
		Code int          `json:"code"`
		Data AuthResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Code != 0 || resp.Data.AccessToken == "" || resp.Data.RefreshToken == "" || resp.Data.User.Username != "alice_01" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestLoginHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTestHandler(t)

	registerBody := `{"username":"alice_01","password":"password123"}`
	performRequest(t, h.Register, http.MethodPost, "/api/register", registerBody)

	loginBody := `{"username":"alice_01","password":"password123"}`
	w := performRequest(t, h.Login, http.MethodPost, "/api/login", loginBody)
	if w.Code != http.StatusOK {
		t.Fatalf("Login() status = %d, want 200", w.Code)
	}

	var resp struct {
		Code int          `json:"code"`
		Data AuthResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Code != 0 || resp.Data.AccessToken == "" || resp.Data.RefreshToken == "" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestHandlerRejectsBadBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTestHandler(t)

	w := performRequest(t, h.Login, http.MethodPost, "/api/login", `{"username":"a"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Login() status = %d, want 400", w.Code)
	}
}

func TestTokenLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _, sessionService := newTestHandlerWithSession(t)

	register := performRequest(t, h.Register, http.MethodPost, "/api/register", `{"username":"bob_01","password":"password123"}`)
	if register.Code != http.StatusOK {
		t.Fatalf("Register() status = %d, want 200", register.Code)
	}
	var auth struct {
		Data AuthResponse `json:"data"`
	}
	if err := json.Unmarshal(register.Body.Bytes(), &auth); err != nil {
		t.Fatalf("unmarshal register response: %v", err)
	}
	if auth.Data.User.ID == 0 {
		t.Fatal("Register() returned user id 0")
	}

	// 注册成功拿到的 access 与 refresh 必须能各自通过校验。
	if _, err := sessionService.Refresh(t.Context(), auth.Data.RefreshToken); err != nil {
		t.Fatalf("first Refresh() error = %v", err)
	}
	if _, err := sessionService.Refresh(t.Context(), auth.Data.RefreshToken); !errors.Is(err, domain.ErrRefreshReused) {
		t.Fatalf("reused Refresh() error = %v, want ErrRefreshReused", err)
	}
}

func newTestHandler(t *testing.T) (*Handler, *fakeRepository) {
	t.Helper()
	h, repo, _ := newTestHandlerWithSession(t)
	return h, repo
}

func newTestHandlerWithSession(t *testing.T) (*Handler, *fakeRepository, *session.Service) {
	t.Helper()
	manager, err := jwt.NewManager("secret-with-enough-bytes-1234567", 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	repo := newFakeRepository()
	sessionService := session.NewService(manager, testutil.NewRedis(t))
	return NewHandler(NewService(repo), sessionService), repo, sessionService
}

func performRequest(t *testing.T, handler gin.HandlerFunc, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	engine := gin.New()
	engine.Handle(method, path, handler)

	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}
