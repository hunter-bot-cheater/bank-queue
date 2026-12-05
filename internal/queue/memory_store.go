package queue

import (
	"context"
	"errors"
	"sort"

	"bank-queue/internal/model"
)

// errMemoryStore 是内存仓储的模拟失败错误。
var errMemoryStore = errors.New("memory store failure")

// MemoryStore 是 Store 的内存实现，供单元测试与路由测试使用。
// 它不连接数据库，所以能在毫秒级完成一次完整取号流程。
// 它记录号票、窗口与历史的快照，不模拟真实事务隔离。
// FailCreate、FailUpdate、FailLog 用来触发服务层的回滚分支。
// 写方法直接改 map，读方法返回副本，避免测试用例拿到内部指针后互相污染。
type MemoryStore struct {
	Tickets map[string]*model.Ticket
	Windows map[uint]*model.Window
	Logs    map[uint][]model.WindowLog

	FailCreate bool
	FailUpdate bool
	FailLog    bool
}

// NewMemoryStore 创建空的内存仓储。
// 调用方需要自己往 Windows 里放窗口，服务才能对窗口执行叫号。
// 号票主键从 1 开始自增，与 MySQL 的自增行为保持一致，测试断言不会因实现换了而失效。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		Tickets: make(map[string]*model.Ticket),
		Windows: make(map[uint]*model.Window),
		Logs:    make(map[uint][]model.WindowLog),
	}
}

// WithTransaction 直接执行回调，内存实现不需要真正事务。
// 回调返回错误时调用方负责内存回滚，这里不做任何补偿。
func (s *MemoryStore) WithTransaction(ctx context.Context, fn func(tx Store) error) error {
	return fn(s)
}

// CreateTicket 写入号票并分配模拟主键。
// FailCreate 打开时返回错误，用于触发服务层的入队回滚。
func (s *MemoryStore) CreateTicket(_ context.Context, ticket *model.Ticket) error {
	if s.FailCreate {
		return errMemoryStore
	}
	copy := *ticket
	copy.ID = uint(len(s.Tickets) + 1)
	s.Tickets[ticket.TicketNo] = &copy
	ticket.ID = copy.ID
	return nil
}

// UpdateTicket 覆盖号票。
// FailUpdate 打开时返回错误，用于触发叫号、完成、插队与暂停的回滚。
func (s *MemoryStore) UpdateTicket(_ context.Context, ticket *model.Ticket) error {
	if s.FailUpdate {
		return errMemoryStore
	}
	copy := *ticket
	s.Tickets[ticket.TicketNo] = &copy
	return nil
}

// FindTicketByUserRequest 按用户与请求号查幂等记录。
// 返回副本，避免调用方改动影响仓储内部状态。
func (s *MemoryStore) FindTicketByUserRequest(_ context.Context, userID uint, requestID string) (*model.Ticket, error) {
	for _, ticket := range s.Tickets {
		if ticket.UserID == userID && ticket.RequestID == requestID {
			copy := *ticket
			return &copy, nil
		}
	}
	return nil, nil
}

// ListOpenTickets 列出当天未结束的号票，按序号排序。
// 与 MySQL 实现保持一致，把 WAITING 与 CALLED 都返回，重启后窗口才不会卡死。
func (s *MemoryStore) ListOpenTickets(_ context.Context, businessDate string) ([]model.Ticket, error) {
	var result []model.Ticket
	for _, ticket := range s.Tickets {
		if ticket.BusinessDate != businessDate {
			continue
		}
		if ticket.Status != model.TicketWaiting && ticket.Status != model.TicketCalled {
			continue
		}
		result = append(result, *ticket)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Seq < result[j].Seq })
	return result, nil
}

// ListWindows 返回全部窗口，按 id 排序。
// 快照依赖稳定顺序，避免测试结果受 map 遍历影响。
func (s *MemoryStore) ListWindows(_ context.Context) ([]model.Window, error) {
	result := make([]model.Window, 0, len(s.Windows))
	for _, window := range s.Windows {
		result = append(result, *window)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

// UpdateWindow 写入窗口，新建时分配自增 id。
// 主键为 0 视为新增，与 GORM 的 Save 行为保持一致。
func (s *MemoryStore) UpdateWindow(_ context.Context, window *model.Window) error {
	if s.FailUpdate {
		return errMemoryStore
	}
	if window.ID == 0 {
		maxID := uint(0)
		for id := range s.Windows {
			if id > maxID {
				maxID = id
			}
		}
		window.ID = maxID + 1
	}
	copy := *window
	s.Windows[window.ID] = &copy
	return nil
}

// DeleteWindow 删除窗口。
// 关联历史由 DeleteLogsByWindow 处理，两个方法在服务层同一个事务里调用。
func (s *MemoryStore) DeleteWindow(_ context.Context, id uint) error {
	if s.FailUpdate {
		return errMemoryStore
	}
	delete(s.Windows, id)
	return nil
}

// DeleteLogsByWindow 删除某个窗口的全部历史记录。
func (s *MemoryStore) DeleteLogsByWindow(_ context.Context, windowID uint) error {
	if s.FailLog {
		return errMemoryStore
	}
	delete(s.Logs, windowID)
	return nil
}

// CreateLog 追加一条历史记录。
// 主键由当前窗口的记录数推导，只保证测试内唯一。
func (s *MemoryStore) CreateLog(_ context.Context, log *model.WindowLog) error {
	if s.FailLog {
		return errMemoryStore
	}
	copy := *log
	copy.ID = uint(len(s.Logs[log.WindowID]) + 1)
	s.Logs[log.WindowID] = append(s.Logs[log.WindowID], copy)
	log.ID = copy.ID
	return nil
}

// ListRecentLogs 返回某窗口最近 limit 条记录。
func (s *MemoryStore) ListRecentLogs(_ context.Context, windowID uint, limit int) ([]model.WindowLog, error) {
	logs := s.Logs[windowID]
	if len(logs) > limit {
		logs = logs[len(logs)-limit:]
	}
	result := make([]model.WindowLog, len(logs))
	copy(result, logs)
	return result, nil
}

// UpdateLog 覆盖同一条历史记录。
// 找不到主键时静默返回，测试里只更新刚创建的记录。
func (s *MemoryStore) UpdateLog(_ context.Context, log *model.WindowLog) error {
	if s.FailLog {
		return errMemoryStore
	}
	for i := range s.Logs[log.WindowID] {
		if s.Logs[log.WindowID][i].ID == log.ID {
			s.Logs[log.WindowID][i] = *log
			return nil
		}
	}
	return nil
}

// Stats 统计平均等待、已叫号与已完成数。
// 只统计 called_at 非空且业务日期匹配的号票。
func (s *MemoryStore) Stats(_ context.Context, businessDate string) (int64, int, int, error) {
	var total int64
	called := 0
	done := 0
	for _, ticket := range s.Tickets {
		if ticket.BusinessDate != businessDate || ticket.CalledAt == nil {
			continue
		}
		total += ticket.WaitSeconds()
		called++
		if ticket.Status == model.TicketDone {
			done++
		}
	}
	if called == 0 {
		return 0, 0, 0, nil
	}
	return total / int64(called), called, done, nil
}
