package queue

import (
	"strconv"
	"testing"
)

// benchTicket 生成固定长度的测试编号，避免字符串分配主导测量结果。
func benchTicket(i int) string {
	return "A" + strconv.Itoa(10000+i)
}

// BenchmarkEnqueueDequeue 测出入队配对的单次成本，队列容量取题目默认的 100。
func BenchmarkEnqueueDequeue(b *testing.B) {
	q := newRingQueue(100)
	no := benchTicket(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q.Enqueue(no)
		q.Dequeue()
	}
}

// BenchmarkInsertFront 测队头插入，VIP 插队走的就是这条路径。
func BenchmarkInsertFront(b *testing.B) {
	q := newRingQueue(100)
	no := benchTicket(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q.InsertFront(no)
		q.Dequeue()
	}
}

// BenchmarkIndexOf 测顺序查找，队列装满 100 个元素，命中最坏情况的队尾。
func BenchmarkIndexOf(b *testing.B) {
	q := newRingQueue(100)
	for i := 0; i < 100; i++ {
		q.Enqueue(benchTicket(i))
	}
	target := benchTicket(99)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if q.IndexOf(target) != 99 {
			b.Fatal("unexpected index")
		}
	}
}

// BenchmarkEnqueueDequeueLarge 用 10000 容量再测一次，观察容量扩大后的常数变化。
func BenchmarkEnqueueDequeueLarge(b *testing.B) {
	q := newRingQueue(10000)
	no := benchTicket(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q.Enqueue(no)
		q.Dequeue()
	}
}
