package realtime

import (
	"testing"
)

// newTestClient 创建不带真实连接、只测登记与投递的客户端。
func newTestClient(userID uint) *Client {
	return &Client{
		userID: userID,
		send:   make(chan []byte, 4),
		closed: make(chan struct{}),
	}
}

func TestHubBroadcastReachesAll(t *testing.T) {
	hub := NewHub()
	guest := newTestClient(0)
	member := newTestClient(7)
	hub.Register(guest)
	hub.Register(member)

	hub.Broadcast(map[string]string{"type": "queue.snapshot"})

	if len(guest.send) != 1 {
		t.Fatalf("guest got %d messages, want 1", len(guest.send))
	}
	if len(member.send) != 1 {
		t.Fatalf("member got %d messages, want 1", len(member.send))
	}
}

func TestHubPushToUserOnly(t *testing.T) {
	hub := NewHub()
	first := newTestClient(7)
	second := newTestClient(8)
	hub.Register(first)
	hub.Register(second)

	hub.PushToUser(7, map[string]string{"type": "ticket.called"})

	if len(first.send) != 1 {
		t.Fatalf("first client got %d messages, want 1", len(first.send))
	}
	if len(second.send) != 0 {
		t.Fatalf("second client got %d messages, want 0", len(second.send))
	}

	hub.Unregister(first)
	hub.PushToUser(7, map[string]string{"type": "ticket.called"})
	if len(first.send) != 1 {
		t.Fatal("unregistered client still received a message")
	}
}

func TestHubDropsSlowClient(t *testing.T) {
	hub := NewHub()
	slow := newTestClient(7)
	slow.send = make(chan []byte)
	hub.Register(slow)

	hub.PushToUser(7, map[string]string{"type": "queue.snapshot"})

	if !isClosed(slow.closed) {
		t.Fatal("slow client was not closed")
	}
	// 被踢掉的客户端不应再留在登记表里。
	hub.PushToUser(7, map[string]string{"type": "queue.snapshot"})
	if !isClosed(slow.closed) {
		t.Fatal("unregistered client was touched again")
	}
}

// isClosed 判断关闭广播是否已经发出。
func isClosed(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
