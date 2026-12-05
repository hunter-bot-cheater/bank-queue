package queue

import "bank-queue/internal/model"

// historyBuffer 是每个窗口最近 N 条叫号记录的环形缓冲。
// 容量固定，写满后覆盖最旧一条，满足「最近 10 条」要求且内存不随业务增长。
type historyBuffer struct {
	items []model.WindowLog
	head  int
	size  int
}

// newHistoryBuffer 创建指定容量的历史缓冲。
// 容量固定，写满后覆盖最旧一条，不会随业务量增长。
func newHistoryBuffer(capacity int) *historyBuffer {
	return &historyBuffer{items: make([]model.WindowLog, capacity)}
}

// Add 追加一条记录，满了就覆盖最旧的一条。
// head 指向最旧元素，覆盖后 head 前进一步，缓冲区里始终是最近的 N 条。
func (b *historyBuffer) Add(log model.WindowLog) {
	capacity := len(b.items)
	if b.size < capacity {
		index := (b.head + b.size) % capacity
		b.items[index] = log
		b.size++
		return
	}
	b.items[b.head] = log
	b.head = (b.head + 1) % capacity
}

// List 按时间从旧到新返回记录。
// 返回新切片，调用方改动不会影响缓冲内部。
func (b *historyBuffer) List() []model.WindowLog {
	result := make([]model.WindowLog, 0, b.size)
	for i := 0; i < b.size; i++ {
		result = append(result, b.items[(b.head+i)%len(b.items)])
	}
	return result
}

// Last 返回最后一条记录的副本。
// 空缓冲返回零值与 false，调用方据此判断是否可更新。
func (b *historyBuffer) Last() (model.WindowLog, bool) {
	if b.size == 0 {
		return model.WindowLog{}, false
	}
	index := (b.head + b.size - 1) % len(b.items)
	return b.items[index], true
}

// UpdateLast 更新最后一条记录，完成时用它回填结束时间。
func (b *historyBuffer) UpdateLast(fn func(*model.WindowLog)) {
	if b.size == 0 {
		return
	}
	index := (b.head + b.size - 1) % len(b.items)
	fn(&b.items[index])
}

// RemoveLast 删除最后一条记录，数据库提交失败时用它回滚。
// 删除后 size 减一，head 保持不变。
func (b *historyBuffer) RemoveLast() {
	if b.size == 0 {
		return
	}
	index := (b.head + b.size - 1) % len(b.items)
	b.items[index] = model.WindowLog{}
	b.size--
}
