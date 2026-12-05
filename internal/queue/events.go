package queue

// 事件类型常量。
// snapshot 是广播用的全量状态，ticket.called 是登录用户才收的定向通知。
// 新增事件类型要同步更新前端的分支处理，否则客户端会静默忽略。
const (
	EventQueueSnapshot = "queue.snapshot"
	EventTicketCalled  = "ticket.called"
)

// Event 是推送给前端的一条消息。
// Data 的具体结构由 Type 决定，客户端按 Type 分支解析。
// Version 单调递增，客户端丢弃 version 小于等于当前值的旧包，避免广播乱序。
type Event struct {
	Type    string `json:"type"`
	Version int64  `json:"version"`
	Data    any    `json:"data"`
}

// EventPublisher 抽象事件发布，queue 包不依赖具体 WebSocket Hub。
// Publish 广播给所有连接，PublishToUser 只发给指定用户的连接。
// 实现由 router 在装配期注入，P1 阶段可以用 noopPublisher 占位。
type EventPublisher interface {
	Publish(event Event)
	PublishToUser(userID uint, event Event)
}

// HubPublisher 是 Hub 需要实现的最小接口。
// 定义在 queue 包，避免领域层 import realtime。
type HubPublisher interface {
	Broadcast(message any)
	PushToUser(userID uint, message any)
}

// hubPublisher 把领域事件转发给 WebSocket Hub。
type hubPublisher struct {
	hub HubPublisher
}

// NewHubPublisher 创建基于 Hub 的事件发布器。
func NewHubPublisher(hub HubPublisher) EventPublisher {
	return &hubPublisher{hub: hub}
}

// Publish 广播一条事件。
func (p *hubPublisher) Publish(event Event) {
	p.hub.Broadcast(event)
}

// PublishToUser 定向投递一条事件。
func (p *hubPublisher) PublishToUser(userID uint, event Event) {
	p.hub.PushToUser(userID, event)
}

// noopPublisher 丢弃所有事件。
// 单机轮询阶段用它占住扩展点，P4 接入 Hub 后替换。
type noopPublisher struct{}

// Publish 丢弃广播事件。
func (noopPublisher) Publish(Event) {}

// PublishToUser 丢弃定向事件。
func (noopPublisher) PublishToUser(uint, Event) {}
