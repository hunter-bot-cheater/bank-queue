package queue

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"bank-queue/internal/model"
)

// Store 是排队模块的数据访问边界。
// service 只认接口，单测用内存实现，不需要启动 MySQL。
// WithTransaction 把一组写操作包进同一事务，service 在锁内调用它。
// 接口只留服务真正用到的方法：多一个方法就多一份测试替身的维护成本。
type Store interface {
	WithTransaction(ctx context.Context, fn func(tx Store) error) error
	CreateTicket(ctx context.Context, ticket *model.Ticket) error
	UpdateTicket(ctx context.Context, ticket *model.Ticket) error
	FindTicketByUserRequest(ctx context.Context, userID uint, requestID string) (*model.Ticket, error)
	ListOpenTickets(ctx context.Context, businessDate string) ([]model.Ticket, error)
	ListWindows(ctx context.Context) ([]model.Window, error)
	UpdateWindow(ctx context.Context, window *model.Window) error
	DeleteWindow(ctx context.Context, id uint) error
	DeleteLogsByWindow(ctx context.Context, windowID uint) error
	CreateLog(ctx context.Context, log *model.WindowLog) error
	ListRecentLogs(ctx context.Context, windowID uint, limit int) ([]model.WindowLog, error)
	UpdateLog(ctx context.Context, log *model.WindowLog) error
	Stats(ctx context.Context, businessDate string) (avgWait int64, called int, done int, err error)
}

// Sequencer 生成每日号序。
// Redis INCR 保证并发取号拿到的序号不重复，数据库唯一索引再做兜底。
// 实现在 sequencer.go，由 router 装配后注入 service。
type Sequencer interface {
	Next(ctx context.Context, businessDate, kind string) (int, error)
}

// gormStore 是 Store 的 MySQL 实现。
// 事务回调里拿到的是同一个类型，只是 db 换成了事务句柄。
type gormStore struct {
	db *gorm.DB
}

// NewStore 创建 GORM 实现。db 在装配期已校验。
func NewStore(db *gorm.DB) Store {
	return &gormStore{db: db}
}

// WithTransaction 在事务里把同一个 store 实现传给回调。
// 回调返回的任何错误都会回滚，由 service 负责锁内内存回滚。
func (s *gormStore) WithTransaction(ctx context.Context, fn func(tx Store) error) error {
	return s.db.WithContext(ctx).Transaction(func(txDB *gorm.DB) error {
		return fn(&gormStore{db: txDB})
	})
}

// CreateTicket 插入号票。唯一键冲突交给调用方按幂等逻辑处理。
func (s *gormStore) CreateTicket(ctx context.Context, ticket *model.Ticket) error {
	// 唯一键冲突由调用方处理，仓储层不把数据库错误翻译成业务错误。
	return s.db.WithContext(ctx).Create(ticket).Error
}

// UpdateTicket 按主键更新号票全部字段。
func (s *gormStore) UpdateTicket(ctx context.Context, ticket *model.Ticket) error {
	return s.db.WithContext(ctx).Save(ticket).Error
}

// FindTicketByUserRequest 查同一取号请求的幂等结果。
func (s *gormStore) FindTicketByUserRequest(ctx context.Context, userID uint, requestID string) (*model.Ticket, error) {
	var ticket model.Ticket
	err := s.db.WithContext(ctx).
		Where("user_id = ? AND request_id = ?", userID, requestID).
		First(&ticket).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &ticket, err
}

// DeleteWindow 删除窗口。
// 调用方已经确认窗口空闲且不是最后一个，仓储层只做删除。
func (s *gormStore) DeleteWindow(ctx context.Context, id uint) error {
	return s.db.WithContext(ctx).Delete(&model.Window{}, id).Error
}

// DeleteLogsByWindow 删除某个窗口的全部叫号历史。
// 窗口没了之后这些记录没有归属，留着只会在按窗口查询时返回空名字。
func (s *gormStore) DeleteLogsByWindow(ctx context.Context, windowID uint) error {
	return s.db.WithContext(ctx).Where("window_id = ?", windowID).Delete(&model.WindowLog{}).Error
}

// ListOpenTickets 列出当天未结束的号票，包含等待中与办理中两种状态。
// 只查 WAITING 不够：重启时窗口可能是 BUSY，它对应的 CALLED 号票必须能查回来，
// 否则那个窗口既不能叫号也不能完成，直接卡死。
func (s *gormStore) ListOpenTickets(ctx context.Context, businessDate string) ([]model.Ticket, error) {
	var tickets []model.Ticket
	// 按 seq 升序重建队列，保证重启后的出队顺序与重启前一致。
	err := s.db.WithContext(ctx).
		Where("business_date = ? AND status IN ?", businessDate, []string{model.TicketWaiting, model.TicketCalled}).
		Order("seq asc").
		Find(&tickets).Error
	return tickets, err
}

// ListWindows 返回全部窗口，按 id 排序保证输出稳定。
func (s *gormStore) ListWindows(ctx context.Context) ([]model.Window, error) {
	var windows []model.Window
	err := s.db.WithContext(ctx).Order("id asc").Find(&windows).Error
	return windows, err
}

// UpdateWindow 按主键更新窗口状态。
func (s *gormStore) UpdateWindow(ctx context.Context, window *model.Window) error {
	return s.db.WithContext(ctx).Save(window).Error
}

// CreateLog 插入一条叫号历史。
func (s *gormStore) CreateLog(ctx context.Context, log *model.WindowLog) error {
	return s.db.WithContext(ctx).Create(log).Error
}

// ListRecentLogs 取某窗口最近 limit 条记录。
func (s *gormStore) ListRecentLogs(ctx context.Context, windowID uint, limit int) ([]model.WindowLog, error) {
	var logs []model.WindowLog
	// 按主键倒序取最近记录，再按正序写入内存环形缓冲。
	err := s.db.WithContext(ctx).
		Where("window_id = ?", windowID).
		Order("id desc").
		Limit(limit).
		Find(&logs).Error
	return logs, err
}

// UpdateLog 回填完成时间等字段。
func (s *gormStore) UpdateLog(ctx context.Context, log *model.WindowLog) error {
	return s.db.WithContext(ctx).Save(log).Error
}

// Stats 统计当天的平均等待秒数、已叫号数与已完成数。
// 时间差在 Go 里算，避免依赖 MySQL 的 TIMESTAMPDIFF 方言。
func (s *gormStore) Stats(ctx context.Context, businessDate string) (int64, int, int, error) {
	var tickets []model.Ticket
	err := s.db.WithContext(ctx).
		Where("business_date = ? AND called_at IS NOT NULL", businessDate).
		Find(&tickets).Error
	if err != nil {
		return 0, 0, 0, err
	}
	if len(tickets) == 0 {
		return 0, 0, 0, nil
	}
	var total int64
	done := 0
	for i := range tickets {
		total += tickets[i].WaitSeconds()
		if tickets[i].Status == model.TicketDone {
			done++
		}
	}
	return total / int64(len(tickets)), len(tickets), done, nil
}
