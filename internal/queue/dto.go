package queue

import "time"

// QueueView 是一条队列对外的可见部分。
// 只暴露编号列表，不含用户身份，游客也能安全看到。
type QueueView struct {
	Waiting int      `json:"waiting"`
	Tickets []string `json:"tickets"`
}

// WindowView 是单个窗口对外的状态。
// state 取 IDLE、BUSY、PAUSED 三者之一，前端据此决定按钮是否可用。
// AvgWaitSeconds 是该窗口最近若干次叫号的平均等待时长，用于大厅窗口卡与柜员台。
type WindowView struct {
	ID             uint   `json:"id"`
	Name           string `json:"name"`
	State          string `json:"state"`
	CurrentTicket  string `json:"current_ticket"`
	AvgWaitSeconds int64  `json:"avg_wait_seconds"`
}

// StatsView 是排队统计。
// Served 是已完成人数，AvgWaitSeconds 是已叫号客户的等待平均值。
type StatsView struct {
	AvgWaitSeconds int64 `json:"avg_wait_seconds"`
	Served         int   `json:"served"`
}

// QueueSnapshot 是广播给所有连接的状态快照。
// 号码、窗口、统计与两条队列的底层布局都在这里，登录用户的定向事件单独发送。
// Ring 与 Queues 来自同一把锁下的同一时刻，前端不再单独轮询，多个页面看到的布局一致。
type QueueSnapshot struct {
	Queues  QueueSnapshotQueues `json:"queues"`
	Windows []WindowView        `json:"windows"`
	Stats   StatsView           `json:"stats"`
	Ring    RingSnapshot        `json:"ring"`
}

// QueueSnapshotQueues 汇总普通与 VIP 两条队列。
// 两条队列独立计数，前端分栏展示，不做合并。
type QueueSnapshotQueues struct {
	Normal QueueView `json:"normal"`
	VIP    QueueView `json:"vip"`
}

// TicketView 是号票对外的可见部分。
// 等待中的票 wait_seconds 为 0，前端用 created_at 自己算已等待时长。
type TicketView struct {
	TicketNo    string     `json:"ticket_no"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"`
	Seq         int        `json:"seq"`
	WindowName  string     `json:"window_name,omitempty"`
	WaitSeconds int64      `json:"wait_seconds"`
	InsertUsed  bool       `json:"insert_used"`
	CreatedAt   time.Time  `json:"created_at"`
	CalledAt    *time.Time `json:"called_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// QueueConfigView 是队列的运行参数，只对管理员可见。
// Capacity 是每条队列的最大等待人数，NormalWaiting 与 VIPWaiting 是当前人数，
// 前端据此提示「缩容前要等队列消化到新容量以下」。
type QueueConfigView struct {
	Capacity      int `json:"capacity"`
	HistoryLimit  int `json:"history_limit"`
	NormalWaiting int `json:"normal_waiting"`
	VipWaiting    int `json:"vip_waiting"`
}

// RingView 是循环队列的内部布局，用来在界面上讲解数据结构。
// Slots 是底层数组原文，只有 head 开始连续 size 个格子是有效数据；
// 下标超过容量会绕回 0，这正是「循环」的含义。
type RingView struct {
	Capacity int      `json:"capacity"`
	Size     int      `json:"size"`
	Head     int      `json:"head"`
	Slots    []string `json:"slots"`
}

// RingSnapshot 汇总两条队列的布局。
type RingSnapshot struct {
	Normal RingView `json:"normal"`
	VIP    RingView `json:"vip"`
}

// CalledEventData 是叫号定向事件的数据。
// 只发给被叫到的用户本人，其他连接收不到这条事件。
type CalledEventData struct {
	TicketNo   string `json:"ticket_no"`
	WindowName string `json:"window"`
}

// toTicketView 把内部号票转成响应结构。
// 窗口名由调用方从窗口表里取，历史票可能已经没有关联窗口。
func toTicketView(ticket *TicketView, windowName string) TicketView {
	view := *ticket
	view.WindowName = windowName
	return view
}

// toRingView 把循环队列的内部状态转成视图。
// 只读四个字段：容量、有效长度、队头下标与底层数组。
func toRingView(q *ringQueue) RingView {
	return RingView{
		Capacity: q.Capacity(),
		Size:     q.Size(),
		Head:     q.Head(),
		Slots:    q.Slots(),
	}
}
