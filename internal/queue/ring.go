package queue

// ringQueue 是定长循环队列，用 head 加 size 表达有效区间。
// 不用 tail 指针，元素位置统一按 (head+i)%cap 计算，绕回时不需要分支。
// 所有方法只在调用方持有服务锁时使用，自身不加锁。
type ringQueue struct {
	items []string
	head  int
	size  int
}

// newRingQueue 创建指定容量的循环队列。
// capacity 必须大于零，构造期由服务保证。
// 队列用 head 加 size 表达有效区间，tail 位置每次现算。
func newRingQueue(capacity int) *ringQueue {
	return &ringQueue{items: make([]string, capacity)}
}

// resizeRing 按新容量重建队列，保留原有元素的相对顺序。
// 调用方必须先保证新容量不小于当前人数，否则 Enqueue 会静默丢弃队尾。
func resizeRing(old *ringQueue, capacity int) *ringQueue {
	next := newRingQueue(capacity)
	for _, ticketNo := range old.List() {
		next.Enqueue(ticketNo)
	}
	return next
}

// Size 返回当前排队人数。
func (q *ringQueue) Size() int {
	return q.size
}

// Full 判断队列是否已满。
// 容量固定，满队列不再入队，对应题目要求的「排队人数已满」提示。
func (q *ringQueue) Full() bool {
	return q.size == len(q.items)
}

// Enqueue 把号票追加到队尾，满队列返回 false。
// tail 每次由 head 加 size 现算，避免多维护一个可能不同步的游标。
func (q *ringQueue) Enqueue(ticketNo string) bool {
	if q.Full() {
		return false
	}
	tail := (q.head + q.size) % len(q.items)
	q.items[tail] = ticketNo
	q.size++
	return true
}

// Dequeue 取出队头，空队列返回 false。
// 移走后把旧槽位清零，避免已出队的编号残留在快照里。
// head 前进一格后取模回到数组开头，形成循环效果。
func (q *ringQueue) Dequeue() (string, bool) {
	if q.size == 0 {
		return "", false
	}
	ticketNo := q.items[q.head]
	q.items[q.head] = ""
	q.head = (q.head + 1) % len(q.items)
	q.size--
	return ticketNo, true
}

// InsertFront 把号票插到队头，满队列返回 false。
// 环形结构上只需 head 回退一格，不需要搬动已有元素。
func (q *ringQueue) InsertFront(ticketNo string) bool {
	if q.Full() {
		return false
	}
	q.head = (q.head - 1 + len(q.items)) % len(q.items)
	q.items[q.head] = ticketNo
	q.size++
	return true
}

// Remove 按编号删除队列中第一个匹配项。
// 通过搬动后续元素保持相对顺序，O(n) 代价。
// 返回 false 表示编号不在队列里，调用方据此判断是否回滚。
func (q *ringQueue) Remove(ticketNo string) bool {
	for i := 0; i < q.size; i++ {
		index := (q.head + i) % len(q.items)
		// 从头往尾扫，找到第一个票号匹配的位置就停下来，进入删除逻辑。
		if q.items[index] != ticketNo {
			continue
		}
		for j := i + 1; j < q.size; j++ {
			from := (q.head + j) % len(q.items)
			to := (q.head + j - 1) % len(q.items)
			// 把 j 位置的元素搬到 j-1，等于跳过被删的那一个。
			q.items[to] = q.items[from]
		}
		// 有效区间缩短一格，原来最后一个有效元素的位置清空。
		tail := (q.head + q.size - 1) % len(q.items)
		q.items[tail] = ""
		q.size--
		return true
	}
	return false
}

// IndexOf 返回编号在队列中的位置，不存在返回 -1。
func (q *ringQueue) IndexOf(ticketNo string) int {
	for i := 0; i < q.size; i++ {
		if q.items[(q.head+i)%len(q.items)] == ticketNo {
			return i
		}
	}
	return -1
}

// InsertAt 把编号插到指定逻辑位置，后面的元素顺延。
// index 等于 size 时追加到队尾，等于 0 时插到队头。
func (q *ringQueue) InsertAt(index int, ticketNo string) bool {
	if index < 0 || index > q.size || q.Full() {
		return false
	}
	for i := q.size; i > index; i-- {
		from := (q.head + i - 1) % len(q.items)
		to := (q.head + i) % len(q.items)
		q.items[to] = q.items[from]
	}
	q.items[(q.head+index)%len(q.items)] = ticketNo
	q.size++
	return true
}

// Slots 返回底层数组的副本，供调试接口展示循环队列的真实布局。
// 返回副本而不是切片本身，避免调用方改到队列内部状态。
func (q *ringQueue) Slots() []string {
	result := make([]string, len(q.items))
	copy(result, q.items)
	return result
}

// Capacity 返回队列容量。
func (q *ringQueue) Capacity() int {
	return len(q.items)
}

// Head 返回队头所在的下标。
func (q *ringQueue) Head() int {
	return q.head
}

// List 按出队顺序返回全部编号。
// 每次新建切片，避免调用方拿到内部数组后改写队列状态。
func (q *ringQueue) List() []string {
	result := make([]string, 0, q.size)
	for i := 0; i < q.size; i++ {
		result = append(result, q.items[(q.head+i)%len(q.items)])
	}
	return result
}
