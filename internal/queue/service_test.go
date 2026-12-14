package queue

import (
	"context"
	"errors"
	"testing"
	"time"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

// fixedClock 返回固定时间，等待时长用例可以精确断言。
type fixedClock struct {
	now time.Time
}

func (c *fixedClock) Now() time.Time {
	return c.now
}

// stepClock 每次调用前进固定步长，用来制造取号与叫号之间的时间差。
type stepClock struct {
	now  time.Time
	step time.Duration
}

func (c *stepClock) Now() time.Time {
	current := c.now
	c.now = c.now.Add(c.step)
	return current
}

// countingSequencer 返回递增序号，模拟 Redis INCR。
type countingSequencer struct {
	next int
}

func (s *countingSequencer) Next(_ context.Context, _ string, _ string) (int, error) {
	s.next++
	return s.next, nil
}

// spyPublisher 记录发布的事件，用于验证版本递增与定向事件。
type spyPublisher struct {
	broadcast []Event
	directed  []Event
	userIDs   []uint
}

func (p *spyPublisher) Publish(event Event) {
	p.broadcast = append(p.broadcast, event)
}

func (p *spyPublisher) PublishToUser(userID uint, event Event) {
	p.userIDs = append(p.userIDs, userID)
	p.directed = append(p.directed, event)
}

// windowView 按 id 找窗口快照，避免依赖 map 的遍历顺序。
func windowView(t *testing.T, snapshot QueueSnapshot, id uint) WindowView {
	t.Helper()
	for _, window := range snapshot.Windows {
		if window.ID == id {
			return window
		}
	}
	t.Fatalf("window %d not found in snapshot", id)
	return WindowView{}
}

func newTestService(t *testing.T, store *MemoryStore, clock Clock) (*Service, *countingSequencer, *spyPublisher) {
	t.Helper()
	seq := &countingSequencer{}
	publisher := &spyPublisher{}
	service, err := NewService(
		ServiceConfig{Capacity: 3, HistoryLimit: 2},
		clock,
		store,
		seq,
		publisher,
	)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	store.Windows[1] = &model.Window{ID: 1, Name: "1号窗口", State: model.WindowIdle}
	store.Windows[2] = &model.Window{ID: 2, Name: "2号窗口", State: model.WindowIdle}
	if err := service.Restore(t.Context()); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}
	return service, seq, publisher
}

func TestTakeNumberCreatesTicketAndEnqueues(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, publisher := newTestService(t, store, clock)

	ticket, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1")
	if err != nil {
		t.Fatalf("TakeNumber() error = %v", err)
	}
	if ticket.TicketNo != "A0001" || ticket.Status != model.TicketWaiting {
		t.Fatalf("unexpected ticket: %+v", ticket)
	}
	snapshot := service.Snapshot()
	if snapshot.Queues.Normal.Waiting != 1 || snapshot.Queues.Normal.Tickets[0] != "A0001" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	if len(publisher.broadcast) != 1 || publisher.broadcast[0].Type != EventQueueSnapshot {
		t.Fatalf("unexpected events: %+v", publisher.broadcast)
	}

	// 重复 request_id 返回同一张票。
	again, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1")
	if err != nil {
		t.Fatalf("TakeNumber(idempotent) error = %v", err)
	}
	if again.TicketNo != "A0001" || service.Snapshot().Queues.Normal.Waiting != 1 {
		t.Fatal("idempotent retry created a second ticket")
	}
}

func TestTakeNumberRejectsInvalidRolesAndDuplicates(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleTeller, "req-1"); !errors.Is(err, domain.ErrNotCustomer) {
		t.Fatalf("TakeNumber(teller) error = %v, want ErrNotCustomer", err)
	}
	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1"); err != nil {
		t.Fatalf("TakeNumber() error = %v", err)
	}
	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-2"); !errors.Is(err, domain.ErrActiveTicketExists) {
		t.Fatalf("TakeNumber(duplicate) error = %v, want ErrActiveTicketExists", err)
	}
}

func TestTakeNumberRollsBackOnStoreFailure(t *testing.T) {
	store := NewMemoryStore()
	store.FailCreate = true
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1"); err == nil {
		t.Fatal("TakeNumber() succeeded with failing store")
	}
	if got := service.Snapshot().Queues.Normal.Waiting; got != 0 {
		t.Fatalf("waiting = %d, want 0 after rollback", got)
	}
	if service.MyTicket(7) != nil {
		t.Fatal("MyTicket() returned a ticket after rollback")
	}
}

func TestTakeNumberEnforcesCapacity(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	for i := 1; i <= 3; i++ {
		if _, err := service.TakeNumber(t.Context(), uint(i), domain.RoleNormal, "req-"+string(rune('0'+i))); err != nil {
			t.Fatalf("TakeNumber(%d) error = %v", i, err)
		}
	}
	if _, err := service.TakeNumber(t.Context(), 9, domain.RoleNormal, "req-9"); !errors.Is(err, domain.ErrQueueFull) {
		t.Fatalf("TakeNumber() error = %v, want ErrQueueFull", err)
	}
}

func TestCallPrefersVIPAndTracksWait(t *testing.T) {
	store := NewMemoryStore()
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	clock := &stepClock{now: base, step: time.Minute}
	service, _, publisher := newTestService(t, store, clock)

	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-normal"); err != nil {
		t.Fatalf("TakeNumber(normal) error = %v", err)
	}
	vip, err := service.TakeNumber(t.Context(), 8, domain.RoleVIP, "req-vip")
	if err != nil {
		t.Fatalf("TakeNumber(vip) error = %v", err)
	}

	called, err := service.Call(t.Context(), 1)
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if called.TicketNo != vip.TicketNo {
		t.Fatalf("Call() returned %s, want VIP %s", called.TicketNo, vip.TicketNo)
	}
	if called.WaitSeconds != 60 {
		t.Fatalf("WaitSeconds = %d, want 60", called.WaitSeconds)
	}
	snapshot := service.Snapshot()
	if snapshot.Queues.VIP.Waiting != 0 || snapshot.Queues.Normal.Waiting != 1 {
		t.Fatalf("unexpected queues after call: %+v", snapshot.Queues)
	}
	view := windowView(t, snapshot, 1)
	if view.State != model.WindowBusy || view.CurrentTicket != vip.TicketNo {
		t.Fatalf("unexpected window: %+v", view)
	}
	if len(publisher.directed) != 1 || publisher.userIDs[0] != 8 {
		t.Fatalf("directed events = %+v, users = %+v", publisher.directed, publisher.userIDs)
	}
	if service.Stats().Served != 0 || service.Stats().AvgWaitSeconds != 60 {
		t.Fatalf("unexpected stats: %+v", service.Stats())
	}
}

func TestCallRejectsBusyAndPausedWindows(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)
	service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1")

	if err := service.Pause(t.Context(), 2); err != nil {
		t.Fatalf("Pause() error = %v", err)
	}
	if _, err := service.Call(t.Context(), 2); !errors.Is(err, domain.ErrWindowNotIdle) {
		t.Fatalf("Call(paused) error = %v, want ErrWindowNotIdle", err)
	}
	if _, err := service.Call(t.Context(), 1); err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if _, err := service.Call(t.Context(), 1); !errors.Is(err, domain.ErrWindowNotIdle) {
		t.Fatalf("Call(busy) error = %v, want ErrWindowNotIdle", err)
	}
	if _, err := service.Call(t.Context(), 99); !errors.Is(err, domain.ErrWindowNotFound) {
		t.Fatalf("Call(missing) error = %v, want ErrWindowNotFound", err)
	}
	if err := service.Resume(t.Context(), 2); err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
}

func TestPauseResumeStateMachine(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	if err := service.Resume(t.Context(), 1); !errors.Is(err, domain.ErrWindowNotPaused) {
		t.Fatalf("Resume(idle) error = %v, want ErrWindowNotPaused", err)
	}
	if err := service.Pause(t.Context(), 1); err != nil {
		t.Fatalf("Pause() error = %v", err)
	}
	if windowView(t, service.Snapshot(), 1).State != model.WindowPaused {
		t.Fatal("window did not enter PAUSED")
	}
	if err := service.Pause(t.Context(), 1); !errors.Is(err, domain.ErrWindowAlreadyPaused) {
		t.Fatalf("Pause(paused) error = %v, want ErrWindowAlreadyPaused", err)
	}
	if err := service.Resume(t.Context(), 1); err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	if windowView(t, service.Snapshot(), 1).State != model.WindowIdle {
		t.Fatal("window did not return to IDLE")
	}
}

func TestPauseOnBusyWindowReportsBusy(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)
	service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1")
	if _, err := service.Call(t.Context(), 1); err != nil {
		t.Fatalf("Call() error = %v", err)
	}

	// 办理中的窗口点暂停，提示必须是「正在办理」而不是「无法叫号」。
	if err := service.Pause(t.Context(), 1); !errors.Is(err, domain.ErrWindowBusy) {
		t.Fatalf("Pause(busy) error = %v, want ErrWindowBusy", err)
	}
	if windowView(t, service.Snapshot(), 1).State != model.WindowBusy {
		t.Fatal("busy window changed state after rejected pause")
	}
}

func TestCompleteWritesHistoryAndFreesWindow(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)
	service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1")
	service.Call(t.Context(), 1)

	done, err := service.Complete(t.Context(), 1)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if done.Status != model.TicketDone || done.CompletedAt == nil {
		t.Fatalf("unexpected ticket: %+v", done)
	}
	snapshot := service.Snapshot()
	view := windowView(t, snapshot, 1)
	if view.State != model.WindowIdle || view.CurrentTicket != "" {
		t.Fatalf("window not freed: %+v", view)
	}
	history := service.WindowHistory(1)
	if len(history) != 1 || history[0].CompletedAt == nil {
		t.Fatalf("unexpected history: %+v", history)
	}
	// 缓冲里的记录必须带上数据库回填的主键，否则完成时无法按主键更新这一行。
	if history[0].ID == 0 {
		t.Fatalf("history record has no primary key: %+v", history[0])
	}
	stored := store.Logs[1]
	if len(stored) != 1 || stored[0].CompletedAt == nil {
		t.Fatalf("window log was not updated: %+v", stored)
	}
	if service.Stats().Served != 1 {
		t.Fatalf("Served = %d, want 1", service.Stats().Served)
	}
	if _, err := service.Complete(t.Context(), 1); !errors.Is(err, domain.ErrWindowNotBusy) {
		t.Fatalf("Complete(idle) error = %v, want ErrWindowNotBusy", err)
	}
}

func TestTicketStaysVisibleAfterCallAndComplete(t *testing.T) {
	store := NewMemoryStore()
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	clock := &stepClock{now: base, step: time.Minute}
	service, _, _ := newTestService(t, store, clock)

	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1"); err != nil {
		t.Fatalf("TakeNumber() error = %v", err)
	}
	// 号票离开队列后仍占着用户，页面要能看到「已被叫号」，也不能再取一张。
	if _, err := service.Call(t.Context(), 1); err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	called := service.MyTicket(7)
	if called == nil || called.Status != model.TicketCalled {
		t.Fatalf("MyTicket() after call = %+v, want CALLED", called)
	}
	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-2"); !errors.Is(err, domain.ErrActiveTicketExists) {
		t.Fatalf("TakeNumber(called) error = %v, want ErrActiveTicketExists", err)
	}

	// 业务办结后返回结束状态，页面显示「本次办理已结束」，此时才允许再取号。
	if _, err := service.Complete(t.Context(), 1); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	done := service.MyTicket(7)
	if done == nil || done.Status != model.TicketDone {
		t.Fatalf("MyTicket() after complete = %+v, want DONE", done)
	}
	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-3"); err != nil {
		t.Fatalf("TakeNumber() after done error = %v", err)
	}
}

func TestWindowHistoryNewestFirstAndAvgWait(t *testing.T) {
	store := NewMemoryStore()
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	clock := &stepClock{now: base, step: time.Minute}
	service, _, _ := newTestService(t, store, clock)

	// 依次取号并叫号两次，第二条记录的叫号时间更晚，应排在前面。
	for i := 1; i <= 2; i++ {
		userID := uint(6 + i)
		if _, err := service.TakeNumber(t.Context(), userID, domain.RoleNormal, "req-"+string(rune('0'+i))); err != nil {
			t.Fatalf("TakeNumber(%d) error = %v", i, err)
		}
		if _, err := service.Call(t.Context(), 1); err != nil {
			t.Fatalf("Call(%d) error = %v", i, err)
		}
		if _, err := service.Complete(t.Context(), 1); err != nil {
			t.Fatalf("Complete(%d) error = %v", i, err)
		}
	}

	history := service.WindowHistory(1)
	if len(history) != 2 {
		t.Fatalf("history length = %d, want 2", len(history))
	}
	if history[0].TicketNo != "A0002" {
		t.Fatalf("history[0] = %s, want A0002", history[0].TicketNo)
	}
	view := windowView(t, service.Snapshot(), 1)
	if view.AvgWaitSeconds <= 0 {
		t.Fatalf("AvgWaitSeconds = %d, want positive", view.AvgWaitSeconds)
	}
}

func TestCallRollsBackOnStoreFailure(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)
	service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1")
	store.FailUpdate = true

	if _, err := service.Call(t.Context(), 1); err == nil {
		t.Fatal("Call() succeeded with failing store")
	}
	snapshot := service.Snapshot()
	if snapshot.Queues.Normal.Waiting != 1 || windowView(t, snapshot, 1).State != model.WindowIdle {
		t.Fatalf("state not rolled back: %+v", snapshot)
	}
	if len(service.WindowHistory(1)) != 0 {
		t.Fatal("history not rolled back")
	}
	if service.MyTicket(7) == nil {
		t.Fatal("active ticket index not restored")
	}
}

func TestVIPInsertOnce(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-normal")
	first, err := service.TakeNumber(t.Context(), 8, domain.RoleVIP, "req-vip-1")
	if err != nil {
		t.Fatalf("TakeNumber(vip1) error = %v", err)
	}
	second, err := service.TakeNumber(t.Context(), 9, domain.RoleVIP, "req-vip-2")
	if err != nil {
		t.Fatalf("TakeNumber(vip2) error = %v", err)
	}

	if _, err := service.Insert(t.Context(), 9, first.TicketNo); !errors.Is(err, domain.ErrNotTicketOwner) {
		t.Fatalf("Insert(other owner) error = %v, want ErrNotTicketOwner", err)
	}
	if _, err := service.Insert(t.Context(), 7, "A0001"); !errors.Is(err, domain.ErrNotVIP) {
		t.Fatalf("Insert(normal) error = %v, want ErrNotVIP", err)
	}

	if _, err := service.Insert(t.Context(), 8, first.TicketNo); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	want := []string{first.TicketNo, second.TicketNo}
	got := service.Snapshot().Queues.VIP.Tickets
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("VIP queue = %v, want %v", got, want)
	}
	if _, err := service.Insert(t.Context(), 8, first.TicketNo); !errors.Is(err, domain.ErrInsertUsed) {
		t.Fatalf("Insert(second) error = %v, want ErrInsertUsed", err)
	}
}

func TestInsertRollsBackOnStoreFailure(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)
	service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-normal")
	vip, err := service.TakeNumber(t.Context(), 8, domain.RoleVIP, "req-vip")
	if err != nil {
		t.Fatalf("TakeNumber(vip) error = %v", err)
	}

	store.FailUpdate = true
	if _, err := service.Insert(t.Context(), 8, vip.TicketNo); err == nil {
		t.Fatal("Insert() succeeded with failing store")
	}
	got := service.Snapshot().Queues.VIP.Tickets
	if len(got) != 1 || got[0] != vip.TicketNo {
		t.Fatalf("VIP queue after rollback = %v", got)
	}
	if service.MyTicket(8).InsertUsed {
		t.Fatal("InsertUsed not restored after rollback")
	}
}

func TestRestoreRebuildsQueueAndHistory(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	store.Windows[1] = &model.Window{ID: 1, Name: "1号窗口", State: model.WindowIdle}
	store.Tickets["A0001"] = &model.Ticket{
		TicketNo: "A0001", Kind: model.TicketNormal, Seq: 1,
		BusinessDate: now.Format("2006-01-02"), UserID: 7,
		Status: model.TicketWaiting, CreatedAt: now,
	}
	store.Logs[1] = []model.WindowLog{{ID: 1, WindowID: 1, TicketNo: "A0009", CalledAt: now}}

	clock := &fixedClock{now: now}
	service, err := NewService(
		ServiceConfig{Capacity: 3, HistoryLimit: 2},
		clock,
		store,
		&countingSequencer{},
		&spyPublisher{},
	)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	if err := service.Restore(t.Context()); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}
	snapshot := service.Snapshot()
	if snapshot.Queues.Normal.Waiting != 1 || snapshot.Queues.Normal.Tickets[0] != "A0001" {
		t.Fatalf("queue not restored: %+v", snapshot.Queues)
	}
	if len(service.WindowHistory(1)) != 1 {
		t.Fatal("history not restored")
	}
	if service.MyTicket(7) == nil {
		t.Fatal("active index not restored")
	}
}

func TestEventVersionsIncrease(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, publisher := newTestService(t, store, clock)

	service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-1")
	service.TakeNumber(t.Context(), 8, domain.RoleVIP, "req-2")
	service.Call(t.Context(), 1)

	for i := 1; i < len(publisher.broadcast); i++ {
		if publisher.broadcast[i].Version <= publisher.broadcast[i-1].Version {
			t.Fatalf("versions not increasing: %+v", publisher.broadcast)
		}
	}
	if len(publisher.directed) != 1 || publisher.directed[0].Version != publisher.broadcast[len(publisher.broadcast)-1].Version-1 {
		t.Fatalf("directed event version out of order: %+v", publisher.directed)
	}
}

// TestSnapshotOrdersWindowsByID 校验快照里的窗口按 id 升序。
// 窗口存在 map 里，直接遍历顺序是随机的，前端会看到卡片反复跳位。
func TestSnapshotOrdersWindowsByID(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, err := NewService(
		ServiceConfig{Capacity: 3, HistoryLimit: 2},
		clock,
		store,
		&countingSequencer{},
		&spyPublisher{},
	)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	// 故意打乱插入顺序，验证输出不依赖 map 的遍历顺序。
	store.Windows[3] = &model.Window{ID: 3, Name: "3号窗口", State: model.WindowIdle}
	store.Windows[1] = &model.Window{ID: 1, Name: "1号窗口", State: model.WindowIdle}
	store.Windows[2] = &model.Window{ID: 2, Name: "2号窗口", State: model.WindowIdle}
	if err := service.Restore(t.Context()); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	snapshot := service.Snapshot()
	if len(snapshot.Windows) != 3 {
		t.Fatalf("window count = %d, want 3", len(snapshot.Windows))
	}
	for i, window := range snapshot.Windows {
		want := uint(i + 1)
		if window.ID != want {
			t.Fatalf("window[%d].ID = %d, want %d", i, window.ID, want)
		}
	}
}

// mutableClock 允许用例手动改时间，用来验证跨天切换。
type mutableClock struct {
	now time.Time
}

func (c *mutableClock) Now() time.Time {
	return c.now
}

// TestRestoreKeepsCalledTicketForBusyWindow 验证重启后办理中的窗口仍能完成。
// 只恢复 WAITING 的票会让 BUSY 窗口找不到当前客户，那个窗口就永久卡死了。
func TestRestoreKeepsCalledTicketForBusyWindow(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	calledAt := now.Add(5 * time.Minute)
	windowID := uint(1)
	store.Windows[1] = &model.Window{ID: 1, Name: "1号窗口", State: model.WindowBusy, CurrentTicket: "A0001"}
	store.Tickets["A0001"] = &model.Ticket{
		ID: 1, TicketNo: "A0001", Kind: model.TicketNormal, Seq: 1,
		BusinessDate: "2026-12-04", UserID: 9, RequestID: "req-1",
		Status: model.TicketCalled, WindowID: &windowID,
		CreatedAt: now, CalledAt: &calledAt,
	}
	store.Logs[1] = []model.WindowLog{{
		ID: 1, WindowID: 1, TicketNo: "A0001", TicketKind: model.TicketNormal,
		WaitSeconds: 300, CalledAt: calledAt,
	}}

	service, err := NewService(
		ServiceConfig{Capacity: 3, HistoryLimit: 2},
		&fixedClock{now: now},
		store,
		&countingSequencer{},
		&spyPublisher{},
	)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	if err := service.Restore(t.Context()); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	done, err := service.Complete(t.Context(), 1)
	if err != nil {
		t.Fatalf("Complete() after restore error = %v", err)
	}
	if done.Status != model.TicketDone {
		t.Fatalf("status = %s, want DONE", done.Status)
	}
	if windowView(t, service.Snapshot(), 1).State != model.WindowIdle {
		t.Fatal("window did not return to IDLE")
	}
}

// TestRestoreRepairsBusyWindowWithoutTicket 验证数据漂移时窗口被修回 IDLE。
// 否则这个窗口既叫不了号也完成不了，演示时直接卡住。
func TestRestoreCompletesOrphanCalledTicket(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	calledAt := now.Add(5 * time.Minute)
	windowID := uint(1)
	// 窗口已经空闲，号票却还停在 CALLED，这是进程在叫号后、完成前退出的残留。
	store.Windows[1] = &model.Window{ID: 1, Name: "1号窗口", State: model.WindowIdle}
	store.Tickets["A0001"] = &model.Ticket{
		ID: 1, TicketNo: "A0001", Kind: model.TicketNormal, Seq: 1,
		BusinessDate: "2026-12-04", UserID: 9, RequestID: "req-1",
		Status: model.TicketCalled, WindowID: &windowID,
		CreatedAt: now, CalledAt: &calledAt,
	}

	service, err := NewService(
		ServiceConfig{Capacity: 3, HistoryLimit: 2},
		&fixedClock{now: now},
		store,
		&countingSequencer{},
		&spyPublisher{},
	)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	if err := service.Restore(t.Context()); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	// 残留票补成已完成后，本人看到的应是结束状态，并且可以正常再取号。
	mine := service.MyTicket(9)
	if mine == nil || mine.Status != model.TicketDone {
		t.Fatalf("MyTicket() = %+v, want DONE", mine)
	}
	if _, err := service.TakeNumber(t.Context(), 9, domain.RoleNormal, "req-2"); err != nil {
		t.Fatalf("TakeNumber() after repair error = %v", err)
	}
}

func TestRestoreRepairsBusyWindowWithoutTicket(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	store.Windows[1] = &model.Window{ID: 1, Name: "1号窗口", State: model.WindowBusy, CurrentTicket: "A9999"}

	service, err := NewService(
		ServiceConfig{Capacity: 3, HistoryLimit: 2},
		&fixedClock{now: now},
		store,
		&countingSequencer{},
		&spyPublisher{},
	)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	if err := service.Restore(t.Context()); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	view := windowView(t, service.Snapshot(), 1)
	if view.State != model.WindowIdle || view.CurrentTicket != "" {
		t.Fatalf("window was not repaired: %+v", view)
	}
	if store.Windows[1].State != model.WindowIdle {
		t.Fatalf("repaired state was not persisted: %+v", store.Windows[1])
	}
}

// TestInsertWorksWhenVIPQueueIsFull 验证队列满员时插队仍然可用。
// 插队只是把已在队列里的号票挪到队头，元素个数不变，不该受满载限制。
func TestInsertWorksWhenVIPQueueIsFull(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	last := ""
	for i := 1; i <= 3; i++ {
		ticket, err := service.TakeNumber(t.Context(), uint(i), domain.RoleVIP, "req-vip-"+string(rune('0'+i)))
		if err != nil {
			t.Fatalf("TakeNumber(%d) error = %v", i, err)
		}
		last = ticket.TicketNo
	}
	if service.Snapshot().Queues.VIP.Waiting != 3 {
		t.Fatalf("vip queue is not full: %+v", service.Snapshot().Queues.VIP)
	}
	if _, err := service.Insert(t.Context(), 3, last); err != nil {
		t.Fatalf("Insert() on full queue error = %v", err)
	}
	if got := service.Snapshot().Queues.VIP.Tickets[0]; got != last {
		t.Fatalf("queue head = %s, want %s", got, last)
	}
}

// TestBusinessDaySwitchesOnlyWhenIdle 验证跨天切换只在现场清空时发生。
// 现场没清空就切日期，号序会从 1 重来，新票与旧票编号相同。
func TestBusinessDaySwitchesOnlyWhenIdle(t *testing.T) {
	store := NewMemoryStore()
	clock := &mutableClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	first, err := service.TakeNumber(t.Context(), 1, domain.RoleNormal, "req-1")
	if err != nil {
		t.Fatalf("TakeNumber() error = %v", err)
	}

	// 队列里还有人，跨天后仍应沿用旧业务日期，保证编号不重复。
	clock.now = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	second, err := service.TakeNumber(t.Context(), 2, domain.RoleNormal, "req-2")
	if err != nil {
		t.Fatalf("TakeNumber() error = %v", err)
	}
	if store.Tickets[second.TicketNo].BusinessDate != "2026-12-04" {
		t.Fatalf("business date advanced with backlog: %s", store.Tickets[second.TicketNo].BusinessDate)
	}
	if first.TicketNo == second.TicketNo {
		t.Fatal("ticket numbers collided across business day switch")
	}

	// 清空现场后再取号，才切到新的一天。
	if _, err := service.Call(t.Context(), 1); err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if _, err := service.Complete(t.Context(), 1); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if _, err := service.Call(t.Context(), 2); err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if _, err := service.Complete(t.Context(), 2); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	clock.now = time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	third, err := service.TakeNumber(t.Context(), 3, domain.RoleNormal, "req-3")
	if err != nil {
		t.Fatalf("TakeNumber() error = %v", err)
	}
	if store.Tickets[third.TicketNo].BusinessDate != "2026-12-06" {
		t.Fatalf("business date did not advance: %s", store.Tickets[third.TicketNo].BusinessDate)
	}
	if service.Stats().Served != 0 || service.Stats().AvgWaitSeconds != 0 {
		t.Fatalf("stats were not reset: %+v", service.Stats())
	}
}

// TestSetCapacity 覆盖容量调整的三条边界：正常扩容、非法值、缩到装不下。
// 缩容必须拒绝，否则已取号客户会在重建队列时被静默丢弃。
func TestSetCapacity(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	view, err := service.SetCapacity(t.Context(), 5)
	if err != nil {
		t.Fatalf("SetCapacity(5) error = %v", err)
	}
	if view.Capacity != 5 || service.Snapshot().Queues.Normal.Waiting != 0 {
		t.Fatalf("unexpected config after resize: %+v", view)
	}

	if _, err := service.SetCapacity(t.Context(), 0); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("SetCapacity(0) error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.SetCapacity(t.Context(), 10001); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("SetCapacity(10001) error = %v, want ErrInvalidInput", err)
	}

	// 三个用户各取一个号，此时普通队列已有 3 人。
	requests := []string{"req-1", "req-2", "req-3"}
	for i := 0; i < len(requests); i++ {
		if _, err := service.TakeNumber(t.Context(), uint(i+1), domain.RoleNormal, requests[i]); err != nil {
			t.Fatalf("TakeNumber(%d) error = %v", i+1, err)
		}
	}
	if _, err := service.SetCapacity(t.Context(), 2); !errors.Is(err, domain.ErrCapacityTooSmall) {
		t.Fatalf("SetCapacity(2) error = %v, want ErrCapacityTooSmall", err)
	}
	// 缩到正好等于当前人数是允许的，队列本身不丢数据。
	if _, err := service.SetCapacity(t.Context(), 3); err != nil {
		t.Fatalf("SetCapacity(3) error = %v", err)
	}
	if got := service.Snapshot().Queues.Normal.Tickets; len(got) != 3 {
		t.Fatalf("tickets lost after resize: %+v", got)
	}
}

// TestRemoveWindow 覆盖删除窗口的四条分支：空闲可删、忙碌拒绝、最后一个拒绝、不存在。
func TestRemoveWindow(t *testing.T) {
	store := NewMemoryStore()
	clock := &fixedClock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	service, _, _ := newTestService(t, store, clock)

	if err := service.RemoveWindow(t.Context(), 2); err != nil {
		t.Fatalf("RemoveWindow(idle) error = %v", err)
	}
	if len(service.Snapshot().Windows) != 1 {
		t.Fatalf("window not removed from snapshot: %+v", service.Snapshot().Windows)
	}
	if err := service.RemoveWindow(t.Context(), 1); !errors.Is(err, domain.ErrLastWindow) {
		t.Fatalf("RemoveWindow(last) error = %v, want ErrLastWindow", err)
	}
	if err := service.RemoveWindow(t.Context(), 99); !errors.Is(err, domain.ErrWindowNotFound) {
		t.Fatalf("RemoveWindow(missing) error = %v, want ErrWindowNotFound", err)
	}

	// 重新建一套两窗口的服务，取号后叫号把窗口置为忙碌。
	store = NewMemoryStore()
	service, _, _ = newTestService(t, store, clock)
	if _, err := service.TakeNumber(t.Context(), 7, domain.RoleNormal, "req-busy"); err != nil {
		t.Fatalf("TakeNumber() error = %v", err)
	}
	if _, err := service.Call(t.Context(), 1); err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if err := service.RemoveWindow(t.Context(), 1); !errors.Is(err, domain.ErrWindowBusy) {
		t.Fatalf("RemoveWindow(busy) error = %v, want ErrWindowBusy", err)
	}
}
