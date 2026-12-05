package queue

import "time"

// Clock 抽象当前时间，测试里用固定实现避免 sleep。
// 生产实现返回系统时间，测试实现可以逐步推进以制造等待时长。
// 等待时长完全由它驱动，生产环境注入 realClock。
type Clock interface {
	Now() time.Time
}

// NewClock 返回使用系统时间的生产实现。
func NewClock() Clock {
	return realClock{}
}

// realClock 返回系统当前时间。
type realClock struct{}

// Now 返回本地时区的当前时间。
func (realClock) Now() time.Time {
	// 直接返回系统时间，不在这里做时区转换。
	// 业务日期由服务层按同一时钟格式化，保证号序与时间戳口径一致。
	return time.Now()
}
