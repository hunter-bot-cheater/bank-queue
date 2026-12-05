package realtime

import (
	"log/slog"
	"sync"
)

// Hub 保存全部在线连接。
// 所有 map 读写都经过 mu，慢客户端不会阻塞广播。
// guests 收游客连接，users 按用户 id 收登录连接，定向事件只发给后者。
type Hub struct {
	mu     sync.RWMutex
	guests map[*Client]struct{}
	users  map[uint]map[*Client]struct{}
}

// NewHub 创建空 Hub。
// 进程内通常只有一个实例，由 main 装配后注入各模块。
func NewHub() *Hub {
	return &Hub{
		guests: make(map[*Client]struct{}),
		users:  make(map[uint]map[*Client]struct{}),
	}
}

// Register 登记一条连接。userID 为 0 时进入游客集合。
// 同一用户的多条连接共用一个集合，PushToUser 才能一次覆盖多标签页。
func (h *Hub) Register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if client.userID == 0 {
		h.guests[client] = struct{}{}
		return
	}
	// 集合按需创建，避免给从未上线的用户预留空 map。
	set, ok := h.users[client.userID]
	if !ok {
		set = make(map[*Client]struct{})
		h.users[client.userID] = set
	}
	set[client] = struct{}{}
}

// Unregister 摘掉一条连接，删除后不留空集合。
// 空集合若留着，PushToUser 会拿到一个空切片，虽然无害但会掩盖泄漏。
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if client.userID == 0 {
		delete(h.guests, client)
		return
	}
	set, ok := h.users[client.userID]
	if !ok {
		return
	}
	delete(set, client)
	if len(set) == 0 {
		delete(h.users, client.userID)
	}
}

// Broadcast 给全部连接广播一条消息。
// 持锁期间只拷连接清单，真正的网络写在锁外，避免慢客户端拖住全局。
func (h *Hub) Broadcast(message any) {
	h.mu.RLock()
	targets := make([]*Client, 0, len(h.guests))
	for client := range h.guests {
		targets = append(targets, client)
	}
	for _, set := range h.users {
		for client := range set {
			targets = append(targets, client)
		}
	}
	h.mu.RUnlock()
	h.deliver(targets, message)
}

// PushToUser 只给指定用户的连接发消息，游客收不到。
// 同一用户开多个标签页时，每条连接都会收到一份。
func (h *Hub) PushToUser(userID uint, message any) {
	h.mu.RLock()
	set, ok := h.users[userID]
	if !ok {
		h.mu.RUnlock()
		return
	}
	targets := make([]*Client, 0, len(set))
	for client := range set {
		targets = append(targets, client)
	}
	h.mu.RUnlock()
	h.deliver(targets, message)
}

// deliver 逐个投递，发件箱满的慢客户端直接断开并注销。
func (h *Hub) deliver(targets []*Client, message any) {
	for _, client := range targets {
		if client.Send(message) {
			continue
		}
		slog.Warn("drop slow websocket client", "user_id", client.userID)
		client.Close()
		h.Unregister(client)
	}
}

// CloseAll 断开全部连接，供进程退出时调用。
// http.Server.Shutdown 不会处理已升级的连接，这一步必须自己写。
func (h *Hub) CloseAll() {
	h.mu.Lock()
	targets := make([]*Client, 0, len(h.guests))
	for client := range h.guests {
		targets = append(targets, client)
	}
	for _, set := range h.users {
		for client := range set {
			targets = append(targets, client)
		}
	}
	h.guests = make(map[*Client]struct{})
	h.users = make(map[uint]map[*Client]struct{})
	h.mu.Unlock()

	for _, client := range targets {
		client.Close()
	}
}
