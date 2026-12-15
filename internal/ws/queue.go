// Package ws 处理 WebSocket 握手与首包推送。
// 队列推送是公开订阅，游客能看快照，写操作仍走 HTTP 加 JWT。
package ws

import (
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"bank-queue/internal/queue"
	"bank-queue/internal/realtime"
	"bank-queue/pkg/jwt"
)

// QueueHandler 负责队列订阅的升级。
// 快照推送公开，token 只用于识别登录用户。
type QueueHandler struct {
	hub       *realtime.Hub
	service   *queue.Service
	jwt       *jwt.Manager
	upgrader  websocket.Upgrader
	snapshotT time.Duration
}

// NewQueueHandler 创建 WS handler。origins 只在浏览器带 Origin 头时校验。
// 五个依赖都在装配期准备好，handler 内部不再判空。
func NewQueueHandler(hub *realtime.Hub, service *queue.Service, manager *jwt.Manager, origins []string) *QueueHandler {
	return &QueueHandler{
		hub:       hub,
		service:   service,
		jwt:       manager,
		upgrader:  websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024, CheckOrigin: OriginChecker(origins)},
		snapshotT: 5 * time.Second,
	}
}

// OriginChecker 按白名单校验 Origin。
// 非浏览器客户端不带 Origin 时放行；浏览器请求按 host 匹配白名单。
func OriginChecker(origins []string) func(*http.Request) bool {
	// 配置里既允许写完整 Origin，也允许只写 host。
	// 两种形态都存成 host，比对时统一按 host 判断。
	allowed := make(map[string]bool, len(origins))
	for _, origin := range origins {
		allowed[origin] = true
		if u, err := url.Parse(origin); err == nil && u.Host != "" {
			allowed[u.Host] = true
		}
	}
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		if allowed[origin] {
			return true
		}
		return allowed[u.Host]
	}
}

// Queue 把连接升级成 WebSocket 并注册到 Hub。
// 读泵占住当前协程，Handler 返回前连接一直有效。
// token 解析失败时降级为游客，不返回 401，保证公开订阅始终可用。
func (h *QueueHandler) Queue(c *gin.Context) {
	userID := uint(0)
	if token := c.Query("token"); token != "" {
		if id, err := h.jwt.ParseAccess(token); err == nil {
			userID = id
		}
	}

	// HTTP 握手成功后连接升级为 WebSocket，后续读写都走 ws 帧而不是 JSON 响应体。
	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "upgrade queue websocket", "error", err)
		return
	}

	client := realtime.NewClient(h.hub, conn, userID)
	h.hub.Register(client)
	go client.WriteLoop()

	// 首包立刻推全量快照，之后定时补一份带新版本的快照，用来修复客户端漏包。
	h.pushSnapshot(client)
	go h.periodicSnapshot(client)

	// 读泵占住当前协程，保证 Handler 返回前连接一直有效。
	client.ReadLoop()
}

// periodicSnapshot 定时推送带新版本的快照，读泵退出后自动停止。
func (h *QueueHandler) periodicSnapshot(client *realtime.Client) {
	ticker := time.NewTicker(h.snapshotT)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if !h.pushSnapshot(client) {
				return
			}
		// 连接断开后立刻退出，不等到发送缓冲写满才发现。
		case <-client.Done():
			return
		}
	}
}

// pushSnapshot 给单条连接推一份带版本号的快照。
func (h *QueueHandler) pushSnapshot(client *realtime.Client) bool {
	return client.Send(h.service.SnapshotEvent())
}
