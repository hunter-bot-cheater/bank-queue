package model

import "time"

// 号票状态常量。
// WAITING 在队列里，CALLED 正在办理，DONE 已完成。
// 只有 WAITING 与 CALLED 的票会被 Restore 重新装进内存。
const (
	TicketWaiting = "WAITING"
	TicketCalled  = "CALLED"
	TicketDone    = "DONE"
)

// 号票种类常量。
// normal 对应 A 开头编号，vip 对应 V 开头编号。
const (
	TicketNormal = "normal"
	TicketVIP    = "vip"
)

// Ticket 对应号票表。
// (user_id, request_id) 唯一索引保证同一取号请求重试不会生成两张票。
// (business_date, kind, seq) 唯一索引兜住 Redis 号序可能出现的重复：
// 普通号与 VIP 号各自从 1 开始计数，所以 kind 必须进索引，否则 A0001 与 V0001 会互相冲突。
// ticket_no 只做普通索引，因为展示编号按天重置，全局唯一会让第二天的 A0001 撞号。
type Ticket struct {
	ID           uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	TicketNo     string     `gorm:"size:16;not null;index" json:"ticket_no"`
	Kind         string     `gorm:"size:8;not null;uniqueIndex:idx_ticket_seq" json:"kind"`
	Seq          int        `gorm:"not null;uniqueIndex:idx_ticket_seq" json:"seq"`
	BusinessDate string     `gorm:"size:10;not null;uniqueIndex:idx_ticket_seq" json:"business_date"`
	UserID       uint       `gorm:"not null;index;uniqueIndex:idx_user_request" json:"user_id"`
	RequestID    string     `gorm:"size:64;not null;uniqueIndex:idx_user_request" json:"request_id"`
	Status       string     `gorm:"size:16;not null;default:WAITING" json:"status"`
	InsertUsed   bool       `gorm:"not null;default:false" json:"insert_used"`
	WindowID     *uint      `gorm:"index" json:"window_id,omitempty"`
	CreatedAt    time.Time  `gorm:"not null" json:"created_at"`
	CalledAt     *time.Time `json:"called_at,omitempty"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
}

// WaitSeconds 返回从取号到开始办理的等待秒数。
// 尚未叫号时返回 0，调用方据此区分「等待中」与「刚叫号」。
func (t *Ticket) WaitSeconds() int64 {
	if t.CalledAt == nil {
		return 0
	}
	return int64(t.CalledAt.Sub(t.CreatedAt).Seconds())
}
