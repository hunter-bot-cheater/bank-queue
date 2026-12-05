package queue

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/internal/httputil"
)

func TestQueueHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)
	h := NewHandler(service)

	engine := gin.New()
	engine.POST("/tickets", func(c *gin.Context) {
		httputil.SetUserID(c, 7)
		httputil.SetRole(c, domain.RoleNormal)
		c.Next()
	}, h.TakeNumber)
	engine.GET("/queue", h.Snapshot)
	engine.POST("/windows/:id/call", h.Call)

	resp := performQueueRequest(engine, http.MethodPost, "/tickets", `{"request_id":"req-1"}`)
	if resp.Code != http.StatusOK {
		t.Fatalf("TakeNumber() status = %d, want 200", resp.Code)
	}
	var auth struct {
		Data TicketView `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &auth); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if auth.Data.TicketNo != "A0001" {
		t.Fatalf("ticket no = %s, want A0001", auth.Data.TicketNo)
	}

	resp = performQueueRequest(engine, http.MethodGet, "/queue", "")
	if resp.Code != http.StatusOK {
		t.Fatalf("Snapshot() status = %d, want 200", resp.Code)
	}
	var snapshot struct {
		Data QueueSnapshot `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if snapshot.Data.Queues.Normal.Waiting != 1 {
		t.Fatalf("waiting = %d, want 1", snapshot.Data.Queues.Normal.Waiting)
	}

	resp = performQueueRequest(engine, http.MethodPost, "/windows/1/call", "")
	if resp.Code != http.StatusOK {
		t.Fatalf("Call() status = %d, want 200", resp.Code)
	}
}

func TestQueueHandlersRejectBadInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)
	h := NewHandler(service)

	engine := gin.New()
	engine.POST("/tickets", h.TakeNumber)
	engine.GET("/queue/windows/:id/history", h.WindowHistory)

	if resp := performQueueRequest(engine, http.MethodPost, "/tickets", `{}`); resp.Code != http.StatusBadRequest {
		t.Fatalf("TakeNumber(empty request id) status = %d, want 400", resp.Code)
	}
	if resp := performQueueRequest(engine, http.MethodGet, "/queue/windows/bad/history", ""); resp.Code != http.StatusBadRequest {
		t.Fatalf("WindowHistory(bad id) status = %d, want 400", resp.Code)
	}
}

func performQueueRequest(engine *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}
