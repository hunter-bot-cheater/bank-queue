package queue

import (
	"testing"
	"time"

	"bank-queue/internal/model"
)

func TestHistoryBufferOverwritesOldest(t *testing.T) {
	buffer := newHistoryBuffer(2)
	buffer.Add(model.WindowLog{TicketNo: "A0001"})
	buffer.Add(model.WindowLog{TicketNo: "A0002"})
	buffer.Add(model.WindowLog{TicketNo: "A0003"})

	list := buffer.List()
	if len(list) != 2 || list[0].TicketNo != "A0002" || list[1].TicketNo != "A0003" {
		t.Fatalf("List() = %+v, want A0002 then A0003", list)
	}
}

func TestHistoryBufferUpdateAndRemoveLast(t *testing.T) {
	buffer := newHistoryBuffer(3)
	buffer.Add(model.WindowLog{TicketNo: "A0001"})
	buffer.Add(model.WindowLog{TicketNo: "A0002"})

	buffer.UpdateLast(func(log *model.WindowLog) {
		log.CompletedAt = &[]time.Time{time.Unix(100, 0)}[0]
	})
	last, ok := buffer.Last()
	if !ok || last.TicketNo != "A0002" || last.CompletedAt == nil {
		t.Fatalf("Last() = %+v, %v", last, ok)
	}

	buffer.RemoveLast()
	last, ok = buffer.Last()
	if !ok || last.TicketNo != "A0001" {
		t.Fatalf("Last() after remove = %+v, %v", last, ok)
	}
}
