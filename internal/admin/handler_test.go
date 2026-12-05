package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

func TestAdminHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := newMemoryStore()
	store.users[7] = &model.User{ID: 7, Username: "alice", Role: domain.RoleNormal, Status: domain.StatusActive}
	service := NewService(store, &spyRevoker{})
	h := NewHandler(service)

	engine := gin.New()
	engine.GET("/users", h.ListUsers)
	engine.PATCH("/users/:id/role", h.UpdateRole)
	engine.GET("/tickets", h.ListTickets)

	resp := performAdmin(engine, http.MethodPatch, "/users/7/role", `{"role":"vip"}`)
	if resp.Code != http.StatusOK {
		t.Fatalf("UpdateRole() status = %d, want 200", resp.Code)
	}
	resp = performAdmin(engine, http.MethodGet, "/users", "")
	if resp.Code != http.StatusOK {
		t.Fatalf("ListUsers() status = %d, want 200", resp.Code)
	}
	var body struct {
		Data []UserView `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil || len(body.Data) != 1 || body.Data[0].Role != domain.RoleVIP {
		t.Fatalf("unexpected response: %+v, %v", body, err)
	}
}

func TestAdminHandlersRejectBadInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := NewService(newMemoryStore(), &spyRevoker{})
	h := NewHandler(service)

	engine := gin.New()
	engine.PATCH("/users/:id/role", h.UpdateRole)
	engine.GET("/tickets", h.ListTickets)

	if resp := performAdmin(engine, http.MethodPatch, "/users/bad/role", `{"role":"vip"}`); resp.Code != http.StatusBadRequest {
		t.Fatalf("UpdateRole(bad id) status = %d, want 400", resp.Code)
	}
	if resp := performAdmin(engine, http.MethodPatch, "/users/7/role", `{}`); resp.Code != http.StatusBadRequest {
		t.Fatalf("UpdateRole(empty role) status = %d, want 400", resp.Code)
	}
	if resp := performAdmin(engine, http.MethodGet, "/tickets?limit=bad", ""); resp.Code != http.StatusBadRequest {
		t.Fatalf("ListTickets(bad limit) status = %d, want 400", resp.Code)
	}
}

func performAdmin(engine *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}
