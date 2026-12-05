package queue

import (
	"reflect"
	"testing"
	"time"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

func TestRingQueueWrapAround(t *testing.T) {
	q := newRingQueue(3)
	for _, no := range []string{"A0001", "A0002", "A0003"} {
		if !q.Enqueue(no) {
			t.Fatalf("Enqueue(%s) failed", no)
		}
	}
	if !q.Full() {
		t.Fatal("Full() = false, want true")
	}
	if q.Enqueue("A0004") {
		t.Fatal("Enqueue() succeeded on full queue")
	}

	first, ok := q.Dequeue()
	if !ok || first != "A0001" {
		t.Fatalf("Dequeue() = %s, %v", first, ok)
	}
	if !q.Enqueue("A0004") {
		t.Fatal("Enqueue() failed after dequeue")
	}
	want := []string{"A0002", "A0003", "A0004"}
	if got := q.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("List() = %v, want %v", got, want)
	}

	for _, expected := range want {
		got, ok := q.Dequeue()
		if !ok || got != expected {
			t.Fatalf("Dequeue() = %s, %v, want %s", got, ok, expected)
		}
	}
	if _, ok := q.Dequeue(); ok {
		t.Fatal("Dequeue() succeeded on empty queue")
	}
}

func TestRingQueueRemoveKeepsOrder(t *testing.T) {
	q := newRingQueue(5)
	for _, no := range []string{"A0001", "A0002", "A0003", "A0004"} {
		q.Enqueue(no)
	}
	if !q.Remove("A0002") {
		t.Fatal("Remove() failed")
	}
	want := []string{"A0001", "A0003", "A0004"}
	if got := q.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("List() = %v, want %v", got, want)
	}
}

func TestRingQueueInsertFront(t *testing.T) {
	q := newRingQueue(2)
	q.Enqueue("V0002")
	if !q.InsertFront("V0001") {
		t.Fatal("InsertFront() failed")
	}
	want := []string{"V0001", "V0002"}
	if got := q.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("List() = %v, want %v", got, want)
	}
	if q.InsertFront("V0000") {
		t.Fatal("InsertFront() succeeded on full queue")
	}
}

// TestRingStateShowsWrapAround 验证布局视图能反映下标绕回。
// 容量 3 入队 3 个后出队 2 个再入队 2 个，head 应当停在 2，数据跨过数组末尾接到开头。
func TestRingStateShowsWrapAround(t *testing.T) {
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
	store.Windows[1] = &model.Window{ID: 1, Name: "1号窗口", State: model.WindowIdle}
	if err := service.Restore(t.Context()); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	for i := 1; i <= 3; i++ {
		if _, err := service.TakeNumber(t.Context(), uint(i), domain.RoleNormal, "req-"+string(rune('0'+i))); err != nil {
			t.Fatalf("TakeNumber(%d) error = %v", i, err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := service.Call(t.Context(), 1); err != nil {
			t.Fatalf("Call() error = %v", err)
		}
		if _, err := service.Complete(t.Context(), 1); err != nil {
			t.Fatalf("Complete() error = %v", err)
		}
	}
	for i := 4; i <= 5; i++ {
		if _, err := service.TakeNumber(t.Context(), uint(i), domain.RoleNormal, "req-"+string(rune('0'+i))); err != nil {
			t.Fatalf("TakeNumber(%d) error = %v", i, err)
		}
	}

	state := service.RingState().Normal
	if state.Capacity != 3 || state.Size != 3 {
		t.Fatalf("unexpected ring size: %+v", state)
	}
	if state.Head != 2 {
		t.Fatalf("head = %d, want 2", state.Head)
	}
	if len(state.Slots) != 3 {
		t.Fatalf("slots length = %d, want 3", len(state.Slots))
	}
	// 底层数组是 A0004、A0005、A0003：新号从左往右填回去，最老的号留在下标 2。
	if state.Slots[0] != "A0004" || state.Slots[1] != "A0005" || state.Slots[2] != "A0003" {
		t.Fatalf("unexpected slots: %v", state.Slots)
	}

	// 按出队顺序读，应当从 head 开始绕回，得到 A0003、A0004、A0005。
	want := []string{"A0003", "A0004", "A0005"}
	for i := 0; i < 3; i++ {
		index := (state.Head + i) % state.Capacity
		if state.Slots[index] != want[i] {
			t.Fatalf("logical[%d] = %s, want %s", i, state.Slots[index], want[i])
		}
	}
}
