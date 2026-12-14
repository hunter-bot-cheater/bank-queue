// Package queue 实现银行排队叫号的核心领域逻辑。
// 循环队列、窗口状态机与全部写操作由同一把互斥锁保护，保证并发下状态一致。
// 内存是运行态唯一来源，数据库存号票与历史，重启时从当天 WAITING 号票重建队列。
package queue

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"gorm.io/gorm"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

// maxCapacity 是容量上限，挡住误输入把数组开到几百万格。
const maxCapacity = 10000

// ServiceConfig 是排队服务的运行参数。
// Capacity 是每条队列的最大等待人数，HistoryLimit 是每个窗口保留的历史条数。
type ServiceConfig struct {
	Capacity     int
	HistoryLimit int
}

// Service 是排队领域的入口。
// 一把 mu 同时保护队列、窗口状态、号票索引与历史缓冲，写库也在临界区内完成。
type Service struct {
	mu sync.Mutex

	cfg           ServiceConfig
	clock         Clock
	store         Store
	sequencer     Sequencer
	publisher     EventPublisher
	capacityStore CapacityStore
	businessDay   string
	version       int64

	// 两条循环队列各自独立计数，满载判断互不影响。
	normalQueue *ringQueue
	vipQueue    *ringQueue
	windows     map[uint]*model.Window
	// histories 按窗口 id 存定长环形缓冲，只保留最近若干条。
	// index 用编号找号票，activeByUser 用用户找当前有效号票（等待中或办理中），
	// lastByUser 保存该用户当天最后一张票的视图，办理完成后仍能回显「已结束」。
	histories    map[uint]*historyBuffer
	index        map[string]*model.Ticket
	activeByUser map[uint]string
	lastByUser   map[uint]*TicketView

	// 三个统计值都是增量维护，避免每次查询都扫表。
	// Restore 时从数据库读回起点，保证重启后统计不归零。
	avgWait   int64
	called    int
	completed int
}

// NewService 创建排队服务。
// 依赖在装配期校验，参数非法时返回错误而不是在请求路径上崩溃。
// publisher 允许为 nil，内部替换成 noop 实现，方便轮询阶段接入。
func NewService(cfg ServiceConfig, clock Clock, store Store, sequencer Sequencer, publisher EventPublisher) (*Service, error) {
	if cfg.Capacity <= 0 {
		return nil, errors.New("queue capacity must be positive")
	}
	if cfg.HistoryLimit <= 0 {
		return nil, errors.New("queue history limit must be positive")
	}
	if clock == nil || store == nil || sequencer == nil {
		return nil, errors.New("queue service dependencies are required")
	}
	if publisher == nil {
		publisher = noopPublisher{}
	}
	return &Service{
		cfg:          cfg,
		clock:        clock,
		store:        store,
		sequencer:    sequencer,
		publisher:    publisher,
		businessDay:  clock.Now().Format("2006-01-02"),
		normalQueue:  newRingQueue(cfg.Capacity),
		vipQueue:     newRingQueue(cfg.Capacity),
		windows:      make(map[uint]*model.Window),
		histories:    make(map[uint]*historyBuffer),
		index:        make(map[string]*model.Ticket),
		activeByUser: make(map[uint]string),
		lastByUser:   make(map[uint]*TicketView),
	}, nil
}

// WithCapacityStore 注入容量持久化实现并返回自身。
// 必须在 Restore 之前调用，否则启动时读不到管理员上次改过的容量。
func (s *Service) WithCapacityStore(store CapacityStore) *Service {
	s.capacityStore = store
	return s
}

// Restore 在服务启动时从数据库重建运行态。
// 恢复当天所有未结束号票：WAITING 重新入队，CALLED 只占着用户与窗口，已完成的票留在数据库作为历史。
// 调用时机是 main 完成依赖装配之后、HTTP 服务开始监听之前。
// 返回 error 表示启动失败，调用方应终止进程而不是带着空队列对外服务。
func (s *Service) Restore(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 先把容量恢复成管理员上次设置的值，再让号票入队。
	// 顺序反了的话，超过默认容量的号票会被满队列直接丢掉。
	if err := s.restoreCapacityLocked(ctx); err != nil {
		return err
	}

	windows, err := s.store.ListWindows(ctx)
	if err != nil {
		return fmt.Errorf("restore windows: %w", err)
	}
	for i := range windows {
		window := windows[i]
		s.windows[window.ID] = &window
		s.histories[window.ID] = newHistoryBuffer(s.cfg.HistoryLimit)
		logs, err := s.store.ListRecentLogs(ctx, window.ID, s.cfg.HistoryLimit)
		if err != nil {
			return fmt.Errorf("restore window history: %w", err)
		}
		// 仓储按时间倒序返回，反向写入让缓冲里保持从旧到新。
		for j := len(logs) - 1; j >= 0; j-- {
			s.histories[window.ID].Add(logs[j])
		}
	}

	tickets, err := s.store.ListOpenTickets(ctx, s.businessDay)
	if err != nil {
		return fmt.Errorf("restore open tickets: %w", err)
	}
	// 用切片元素地址建索引，避免循环变量取址导致所有指针指向同一份数据。
	// CALLED 的票只进索引不入队，但它同样占着用户，必须写进 activeByUser，
	// 否则重启后这个人可以再取一张票，而原来的票还在某个窗口办理。
	for i := range tickets {
		ticket := tickets[i]
		s.index[ticket.TicketNo] = &tickets[i]
		s.activeByUser[ticket.UserID] = ticket.TicketNo
		if ticket.Status != model.TicketWaiting {
			continue
		}
		queue := s.normalQueue
		if ticket.Kind == model.TicketVIP {
			queue = s.vipQueue
		}
		queue.Enqueue(ticket.TicketNo)
	}

	// 窗口停在 BUSY 却没有对应的办理中号票，说明数据已经对不上。
	// 把它恢复成 IDLE，避免这个窗口既不能叫号也不能完成，永久卡死。
	if err := s.repairBusyWindows(ctx); err != nil {
		return err
	}

	// 反向的残留同样要处理：号票停在 CALLED，窗口却已经空闲。
	// 顺序放在修复窗口之后，此时 BUSY 窗口与号票的对应关系已经是可信任的。
	if err := s.repairOrphanCalled(ctx); err != nil {
		return err
	}

	avg, called, done, err := s.store.Stats(ctx, s.businessDay)
	if err != nil {
		return fmt.Errorf("restore stats: %w", err)
	}
	s.avgWait = avg
	s.called = called
	s.completed = done
	return nil
}

// repairBusyWindows 把没有对应号票的 BUSY 窗口恢复成 IDLE。
// 只在 Restore 里调用，调用方必须持有锁。
// 典型场景是重启时窗口状态写进了库、号票却已被清理，此时窗口既叫不了号也完成不了。
func (s *Service) repairBusyWindows(ctx context.Context) error {
	for _, window := range s.windows {
		if window.State != model.WindowBusy {
			continue
		}
		if ticket := s.index[window.CurrentTicket]; ticket != nil {
			continue
		}
		window.State = model.WindowIdle
		window.CurrentTicket = ""
		if err := s.store.WithTransaction(ctx, func(tx Store) error {
			return tx.UpdateWindow(ctx, window)
		}); err != nil {
			return fmt.Errorf("repair busy window %d: %w", window.ID, err)
		}
	}
	return nil
}

// repairOrphanCalled 把「已叫号但窗口不在办理」的号票补成已完成。
// 只在 Restore 里调用，调用方必须持有锁。
// 典型场景是进程在叫号与完成之间退出，号票停在 CALLED、窗口已经空闲；
// 不补的话这个人会被一张永远办不完的票挡住，既不能再取号，页面也会一直显示「轮到您了」。
func (s *Service) repairOrphanCalled(ctx context.Context) error {
	now := s.clock.Now()
	for _, ticket := range s.index {
		if ticket.Status != model.TicketCalled {
			continue
		}
		window := (*model.Window)(nil)
		if ticket.WindowID != nil {
			window = s.windows[*ticket.WindowID]
		}
		if window != nil && window.State == model.WindowBusy && window.CurrentTicket == ticket.TicketNo {
			continue
		}
		ticket.Status = model.TicketDone
		ticket.CompletedAt = &now
		if err := s.store.WithTransaction(ctx, func(tx Store) error {
			return tx.UpdateTicket(ctx, ticket)
		}); err != nil {
			return fmt.Errorf("repair called ticket %s: %w", ticket.TicketNo, err)
		}
		delete(s.activeByUser, ticket.UserID)
		// 留一份结束视图，重启后本人打开页面看到的是「已结束」而不是重新取号。
		s.lastByUser[ticket.UserID] = s.ticketView(ticket)
	}
	return nil
}

// ensureBusinessDayLocked 在取号前把业务日期对齐到时钟的当天。
// 只在排队现场清空时切换：还有人在等或还有窗口在办理时保持旧日期，
// 否则号序会从 1 重来，新号票与队列里的旧号票编号相同，索引里会互相覆盖。
func (s *Service) ensureBusinessDayLocked(now time.Time) {
	today := now.Format("2006-01-02")
	if today == s.businessDay {
		return
	}
	if s.normalQueue.Size() > 0 || s.vipQueue.Size() > 0 || s.hasBusyWindowLocked() {
		return
	}
	// 现场已清空，可以安全地进入新的一天。
	// 统计从零开始，昨天数据仍在数据库里，管理端按日期还能查。
	// 按用户记的索引也要一起清掉，否则昨天的号票会挡住今天取号。
	s.businessDay = today
	s.avgWait = 0
	s.called = 0
	s.completed = 0
	s.activeByUser = make(map[uint]string)
	s.lastByUser = make(map[uint]*TicketView)
}

// hasBusyWindowLocked 判断是否还有窗口在办理业务，调用方必须持有锁。
func (s *Service) hasBusyWindowLocked() bool {
	for _, window := range s.windows {
		if window.State == model.WindowBusy {
			return true
		}
	}
	return false
}

// TakeNumber 为用户取号。
// 校验、号序、入队、写库与失败回滚全在同一把锁里，数据库提交失败时精确撤销内存变更。
// 角色决定号票种类，request_id 用于幂等。返回号票视图或 domain 哨兵错误。
func (s *Service) TakeNumber(ctx context.Context, userID uint, role, requestID string) (*TicketView, error) {
	s.mu.Lock()
	var event Event
	defer func() {
		s.mu.Unlock()
		if event.Type != "" {
			s.publisher.Publish(event)
		}
	}()

	// 整个操作只读一次时钟，日期切换与创建时间用同一个基准。
	now := s.clock.Now()
	s.ensureBusinessDayLocked(now)

	// 角色来自 LoadUser 写入的 context，调用方无法伪造。
	// 柜员与管理员不进入队列，直接拒绝。
	if !domain.IsCustomerRole(role) {
		return nil, domain.ErrNotCustomer
	}
	kind := model.TicketNormal
	if role == domain.RoleVIP {
		kind = model.TicketVIP
	}

	// 先查幂等记录，同一 request_id 重试直接返回原号票。
	existing, err := s.store.FindTicketByUserRequest(ctx, userID, requestID)
	if err != nil {
		return nil, err
	}
	// 幂等命中时不重新入队，也不重新取号序。
	// 这样网络超时重试不会让同一用户拿到两张有效票。
	if existing != nil {
		return s.ticketView(existing), nil
	}
	if _, ok := s.activeByUser[userID]; ok {
		return nil, domain.ErrActiveTicketExists
	}

	queue := s.normalQueue
	if kind == model.TicketVIP {
		queue = s.vipQueue
	}
	// 队列满时直接拒绝，不触发号序自增。
	// 提示文案由 response 层统一映射成
	if queue.Full() {
		return nil, domain.ErrQueueFull
	}

	// 号序在入队之前取，Redis 失败时内存还没有副作用。
	// 号票编号由前缀加四位序号组成，跨天靠业务日期区分。
	seq, err := s.sequencer.Next(ctx, s.businessDay, kind)
	if err != nil {
		return nil, err
	}

	prefix := "A"
	if kind == model.TicketVIP {
		prefix = "V"
	}
	ticket := &model.Ticket{
		TicketNo:     fmt.Sprintf("%s%04d", prefix, seq),
		Kind:         kind,
		Seq:          seq,
		BusinessDate: s.businessDay,
		UserID:       userID,
		RequestID:    requestID,
		Status:       model.TicketWaiting,
		CreatedAt:    now,
	}

	// 先改内存再写库。任何写库失败都把刚才的入队与索引撤销。
	queue.Enqueue(ticket.TicketNo)
	s.index[ticket.TicketNo] = ticket
	s.activeByUser[userID] = ticket.TicketNo
	err = s.store.WithTransaction(ctx, func(tx Store) error {
		return tx.CreateTicket(ctx, ticket)
	})
	if err != nil {
		queue.Remove(ticket.TicketNo)
		delete(s.index, ticket.TicketNo)
		delete(s.activeByUser, userID)
		// 唯一索引冲突只可能是同一 request_id 的并发重试。
		// GORM 开启 TranslateError 后统一返回这个哨兵，不用认识 MySQL 错误码。
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			// 并发重试撞唯一索引时回头查已有票，把它当成幂等成功。
			created, findErr := s.store.FindTicketByUserRequest(ctx, userID, requestID)
			if findErr == nil && created != nil {
				s.index[created.TicketNo] = created
				s.activeByUser[userID] = created.TicketNo
				queue.Enqueue(created.TicketNo)
				return s.ticketView(created), nil
			}
		}
		return nil, err
	}

	event = s.snapshotEventLocked()
	return s.ticketView(ticket), nil
}

// Call 为指定窗口叫号。
// VIP 队列非空时先取 VIP 队头，否则取普通队头，窗口必须在 IDLE 状态。
// 成功后窗口进入 BUSY，号票变为 CALLED，并向该用户推送定向事件。
func (s *Service) Call(ctx context.Context, windowID uint) (*TicketView, error) {
	s.mu.Lock()
	window := s.windows[windowID]
	// 窗口不存在与状态不对分开返回，前端据此提示不同文案。
	if window == nil {
		s.mu.Unlock()
		return nil, domain.ErrWindowNotFound
	}
	if window.State != model.WindowIdle {
		s.mu.Unlock()
		return nil, domain.ErrWindowNotIdle
	}

	// 叫号规则：VIP 队列非空先服务 VIP，空了才看普通队列。
	// 严格优先可能让普通客户饥饿，题目明确要求这一策略。
	queue := s.vipQueue
	if queue.Size() == 0 {
		queue = s.normalQueue
	}
	// 两条队列都空时叫号失败，窗口保持 IDLE。
	ticketNo, ok := queue.Dequeue()
	if !ok {
		s.mu.Unlock()
		return nil, domain.ErrQueueEmpty
	}
	ticket := s.index[ticketNo]
	// 号票虽然离开了队列，但仍占着这个用户，直到业务办理完成才释放。
	// 保留 activeByUser 才能让「已被叫号」的人不能重新取号，页面也能显示「轮到您了」。

	now := s.clock.Now()
	ticket.Status = model.TicketCalled
	ticket.CalledAt = &now
	ticket.WindowID = &windowID
	window.State = model.WindowBusy
	window.CurrentTicket = ticketNo

	// 每次叫号写一条历史，等待时长在这一刻定格。
	// 环形缓冲只保留最近 N 条，数据库表保留全量。
	log := model.WindowLog{
		WindowID:    windowID,
		TicketNo:    ticketNo,
		TicketKind:  ticket.Kind,
		WaitSeconds: int64(now.Sub(ticket.CreatedAt).Seconds()),
		CalledAt:    now,
	}

	err := s.store.WithTransaction(ctx, func(tx Store) error {
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}
		if err := tx.UpdateWindow(ctx, window); err != nil {
			return err
		}
		return tx.CreateLog(ctx, &log)
	})
	// 写库失败时把号票插回原队头，保证它仍是下一个被叫到的客户。
	if err != nil {
		// 事务已经回滚数据库，这里只把内存改回叫号前的样子。
		ticket.Status = model.TicketWaiting
		ticket.CalledAt = nil
		ticket.WindowID = nil
		window.State = model.WindowIdle
		window.CurrentTicket = ""
		queue.InsertFront(ticketNo)
		s.activeByUser[ticket.UserID] = ticketNo
		s.mu.Unlock()
		return nil, err
	}

	// 缓冲必须等事务成功后再写，因为 log.ID 要由 GORM 在 CreateLog 时回填。
	// 提前写进去会让缓冲里的副本永远带着 0 号主键，完成时按主键更新就会写错行。
	s.histories[windowID].Add(log)

	// 统计在叫号时累加，重启后由 Restore 从库里读回。
	// 平均值用增量公式更新，避免每次叫号都遍历历史。
	// Restore 时从库里读回 called 与平均值作为起点。
	s.called++
	s.avgWait = (s.avgWait*int64(s.called-1) + log.WaitSeconds) / int64(s.called)
	event := Event{
		Type:    EventTicketCalled,
		Version: s.nextVersionLocked(),
		Data: CalledEventData{
			TicketNo:   ticketNo,
			WindowName: window.Name,
		},
	}
	snapshotEvent := s.snapshotEventLocked()
	s.mu.Unlock()

	s.publisher.Publish(snapshotEvent)
	s.publisher.PublishToUser(ticket.UserID, event)
	return s.ticketView(ticket), nil
}

// Complete 完成窗口当前号票。
// 完成时回填结束时间与历史记录，窗口回到 IDLE 才能继续叫号。
// 调用方应确保窗口处于 BUSY，否则返回 domain 哨兵错误。
func (s *Service) Complete(ctx context.Context, windowID uint) (*TicketView, error) {
	s.mu.Lock()
	window := s.windows[windowID]
	if window == nil {
		s.mu.Unlock()
		return nil, domain.ErrWindowNotFound
	}
	// 完成要求窗口处于 BUSY，与叫号要求的 IDLE 是两条不同的分支。
	if window.State != model.WindowBusy {
		s.mu.Unlock()
		return nil, domain.ErrWindowNotBusy
	}
	ticket := s.index[window.CurrentTicket]
	if ticket == nil {
		s.mu.Unlock()
		return nil, domain.ErrTicketNotFound
	}

	// 完成操作只改当前号票与窗口，不动队列。
	// 结束时间同时回填到号票和历史记录。
	now := s.clock.Now()
	ticket.Status = model.TicketDone
	ticket.CompletedAt = &now
	window.State = model.WindowIdle
	window.CurrentTicket = ""

	// 先复制旧记录，写库失败时按它恢复环形缓冲。
	// 直接改缓冲里的指针会让回滚丢失原始值。
	// 窗口在办理中却没有历史，说明状态与记录已经对不上，直接报错而不是补写新行。
	oldLog, logged := s.histories[windowID].Last()
	if !logged {
		s.mu.Unlock()
		return nil, domain.ErrTicketNotFound
	}
	updated := oldLog
	updated.CompletedAt = &now
	s.histories[windowID].UpdateLast(func(log *model.WindowLog) {
		log.CompletedAt = &now
	})

	err := s.store.WithTransaction(ctx, func(tx Store) error {
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}
		if err := tx.UpdateWindow(ctx, window); err != nil {
			return err
		}
		return tx.UpdateLog(ctx, &updated)
	})
	// 完成失败的回滚要把号票恢复到 CALLED，窗口回到 BUSY。
	// 历史记录用之前复制的 oldLog 整体覆盖。
	if err != nil {
		ticket.Status = model.TicketCalled
		ticket.CompletedAt = nil
		window.State = model.WindowBusy
		window.CurrentTicket = ticket.TicketNo
		s.histories[windowID].UpdateLast(func(log *model.WindowLog) {
			*log = oldLog
		})
		s.mu.Unlock()
		return nil, err
	}

	s.completed++
	view := s.ticketView(ticket)
	// 已完成的票不再留在内存索引里。
	// 不清的话 index 会随当天业务量一直增长，窗口历史也不依赖它。
	// 但要把视图留给本人回显，否则页面会在办完后跳回「取号」按钮。
	delete(s.index, ticket.TicketNo)
	delete(s.activeByUser, ticket.UserID)
	// ticketView 每次都新建结构体，直接保存不会有别名问题。
	s.lastByUser[ticket.UserID] = view
	snapshotEvent := s.snapshotEventLocked()
	s.mu.Unlock()
	s.publisher.Publish(snapshotEvent)
	return view, nil
}

// Pause 暂停指定窗口。
// 只允许 IDLE 窗口暂停，避免办理中的客户被丢在半途。
// 暂停期间窗口不能叫号，恢复后才能重新进入调度。
func (s *Service) Pause(ctx context.Context, windowID uint) error {
	s.mu.Lock()
	window := s.windows[windowID]
	if window == nil {
		s.mu.Unlock()
		return domain.ErrWindowNotFound
	}
	// 暂停只允许 IDLE 窗口，失败原因按实际状态分开返回。
	// BUSY 窗口还有客户在办理，暂停会让状态机无法解释当前票的归属；
	// 已暂停的窗口再点一次属于重复操作，提示「已暂停」比「不是空闲」更准确。
	if window.State == model.WindowBusy {
		s.mu.Unlock()
		return domain.ErrWindowBusy
	}
	if window.State == model.WindowPaused {
		s.mu.Unlock()
		return domain.ErrWindowAlreadyPaused
	}
	window.State = model.WindowPaused
	if err := s.store.WithTransaction(ctx, func(tx Store) error {
		return tx.UpdateWindow(ctx, window)
	}); err != nil {
		window.State = model.WindowIdle
		s.mu.Unlock()
		return err
	}
	snapshotEvent := s.snapshotEventLocked()
	s.mu.Unlock()
	s.publisher.Publish(snapshotEvent)
	return nil
}

// Resume 恢复暂停的窗口，让它重新回到 IDLE 可以叫号。
// 对非 PAUSED 窗口调用会返回 domain.ErrWindowNotPaused。
func (s *Service) Resume(ctx context.Context, windowID uint) error {
	s.mu.Lock()
	window := s.windows[windowID]
	if window == nil {
		s.mu.Unlock()
		return domain.ErrWindowNotFound
	}
	// 恢复是暂停的逆操作，只把状态改回 IDLE。
	// 暂停期间窗口没有当前客户，不需要处理半途业务。
	if window.State != model.WindowPaused {
		s.mu.Unlock()
		return domain.ErrWindowNotPaused
	}
	window.State = model.WindowIdle
	if err := s.store.WithTransaction(ctx, func(tx Store) error {
		return tx.UpdateWindow(ctx, window)
	}); err != nil {
		window.State = model.WindowPaused
		s.mu.Unlock()
		return err
	}
	snapshotEvent := s.snapshotEventLocked()
	s.mu.Unlock()
	s.publisher.Publish(snapshotEvent)
	return nil
}

// Insert 把 VIP 号票插到 VIP 队列队头。
// 每个 VIP 只有一次机会，次数写在号票上并由数据库持久化。
// 校验号票归属、种类、状态与插队次数，任一不满足都返回对应哨兵。
func (s *Service) Insert(ctx context.Context, userID uint, ticketNo string) (*TicketView, error) {
	s.mu.Lock()
	ticket := s.index[ticketNo]
	if ticket == nil {
		s.mu.Unlock()
		return nil, domain.ErrTicketNotFound
	}
	if ticket.UserID != userID {
		s.mu.Unlock()
		return nil, domain.ErrNotTicketOwner
	}
	if ticket.Kind != model.TicketVIP {
		s.mu.Unlock()
		return nil, domain.ErrNotVIP
	}
	// 插队只针对还在队列里的票。
	// 已叫号或已完成的票插队没有意义，按不存在处理。
	if ticket.Status != model.TicketWaiting {
		s.mu.Unlock()
		return nil, domain.ErrTicketNotFound
	}
	// 插队次数写在号票上并持久化，重启后也不会重置。
	// 服务端校验是唯一可信来源，前端按钮状态只做展示。
	if ticket.InsertUsed {
		s.mu.Unlock()
		return nil, domain.ErrInsertUsed
	}
	// 这里不检查队列是否已满：号票本来就在 VIP 队列里，插队只是换个位置，
	// 元素个数不变。检查 Full 反而会在队列恰好满员时错误地拒绝一次合法插队。
	// 号票已经在队列里，先从原位置摘掉再插到队头。
	// 先记下原位置，写库失败时才能精确放回，而不是笼统塞到队尾。
	originalIndex := s.vipQueue.IndexOf(ticketNo)
	s.vipQueue.Remove(ticketNo)
	s.vipQueue.InsertFront(ticketNo)
	ticket.InsertUsed = true
	err := s.store.WithTransaction(ctx, func(tx Store) error {
		return tx.UpdateTicket(ctx, ticket)
	})
	if err != nil {
		s.vipQueue.Remove(ticketNo)
		s.vipQueue.InsertAt(originalIndex, ticketNo)
		ticket.InsertUsed = false
		s.mu.Unlock()
		return nil, err
	}
	view := s.ticketView(ticket)
	snapshotEvent := s.snapshotEventLocked()
	s.mu.Unlock()
	s.publisher.Publish(snapshotEvent)
	return view, nil
}

// Snapshot 返回当前队列快照，供 HTTP 轮询与 WebSocket 首包使用。
// 快照里只有号码、窗口状态与统计，登录与否看到的内容一致。
func (s *Service) Snapshot() QueueSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// SnapshotEvent 在锁内生成带版本号的快照事件。
// WebSocket 首包与定时补丁都用它，保证客户端能按版本丢弃旧包。
func (s *Service) SnapshotEvent() Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Event{
		Type:    EventQueueSnapshot,
		Version: s.nextVersionLocked(),
		Data:    s.snapshotLocked(),
	}
}

// RingState 返回两条队列的底层数组布局。
// 只读，不改任何状态，供前端的「数据结构演示」面板使用。
func (s *Service) RingState() RingSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return RingSnapshot{
		Normal: toRingView(s.normalQueue),
		VIP:    toRingView(s.vipQueue),
	}
}

// Stats 返回当天等待时长统计。
// 平均值在叫号时增量维护，样本数等于已叫号客户数。
func (s *Service) Stats() StatsView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return StatsView{AvgWaitSeconds: s.avgWait, Served: s.completed}
}

// MyTicket 返回该用户当天最近的一张号票。
// 等待中与办理中直接取活动票；业务办完后仍返回结束状态的票，
// 客户端据此显示「本次办理已结束」，而不是立刻跳回取号按钮。
func (s *Service) MyTicket(userID uint) *TicketView {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ticketNo, ok := s.activeByUser[userID]; ok {
		if ticket := s.index[ticketNo]; ticket != nil {
			return s.ticketView(ticket)
		}
	}
	last, ok := s.lastByUser[userID]
	if !ok || last == nil {
		return nil
	}
	// 返回副本，调用方改写字段不会污染内存里保留的视图。
	view := *last
	return &view
}

// WindowHistory 返回某窗口最近的历史记录。
// 结果按时间从新到旧，最新的叫号排在最上面，容量由配置的 HistoryLimit 决定。
func (s *Service) WindowHistory(windowID uint) []model.WindowLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	buffer := s.histories[windowID]
	if buffer == nil {
		return []model.WindowLog{}
	}
	oldest := buffer.List()
	result := make([]model.WindowLog, 0, len(oldest))
	for i := len(oldest) - 1; i >= 0; i-- {
		result = append(result, oldest[i])
	}
	return result
}

// windowAvgWaitLocked 算某窗口最近若干次叫号的平均等待秒数。
// 没有历史记录时返回 0，前端显示成「—」。调用方必须持有锁。
func (s *Service) windowAvgWaitLocked(windowID uint) int64 {
	buffer := s.histories[windowID]
	if buffer == nil {
		return 0
	}
	logs := buffer.List()
	if len(logs) == 0 {
		return 0
	}
	var total int64
	for i := range logs {
		total += logs[i].WaitSeconds
	}
	return total / int64(len(logs))
}

// AddWindow 新增窗口。
// 新窗口状态固定为 IDLE，名字重复时由数据库唯一索引拒绝。
func (s *Service) AddWindow(ctx context.Context, name string) (*model.Window, error) {
	s.mu.Lock()
	var event Event
	defer func() {
		s.mu.Unlock()
		if event.Type != "" {
			s.publisher.Publish(event)
		}
	}()
	window := &model.Window{Name: name, State: model.WindowIdle}
	if err := s.store.WithTransaction(ctx, func(tx Store) error {
		return tx.UpdateWindow(ctx, window)
	}); err != nil {
		return nil, err
	}
	s.windows[window.ID] = window
	s.histories[window.ID] = newHistoryBuffer(s.cfg.HistoryLimit)
	event = s.snapshotEventLocked()
	return window, nil
}

// RemoveWindow 删除一个空闲窗口，连同它的历史记录。
// 正在办理的窗口不允许删，否则那个客户既拿不到结果也没有窗口可回；
// 系统至少保留一个窗口，否则叫号与恢复都无处落脚。
func (s *Service) RemoveWindow(ctx context.Context, windowID uint) error {
	s.mu.Lock()
	var event Event
	defer func() {
		s.mu.Unlock()
		if event.Type != "" {
			s.publisher.Publish(event)
		}
	}()

	window := s.windows[windowID]
	if window == nil {
		return domain.ErrWindowNotFound
	}
	if window.State == model.WindowBusy {
		return domain.ErrWindowBusy
	}
	if len(s.windows) <= 1 {
		return domain.ErrLastWindow
	}

	// 历史与窗口放在同一个事务里删，避免留下查不到窗口名的孤儿记录。
	if err := s.store.WithTransaction(ctx, func(tx Store) error {
		if err := tx.DeleteLogsByWindow(ctx, windowID); err != nil {
			return err
		}
		return tx.DeleteWindow(ctx, windowID)
	}); err != nil {
		return err
	}

	delete(s.windows, windowID)
	delete(s.histories, windowID)
	event = s.snapshotEventLocked()
	return nil
}

// QueueConfig 返回当前容量与两条队列的等待人数，供管理后台展示。
func (s *Service) QueueConfig() QueueConfigView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queueConfigLocked()
}

// SetCapacity 调整每条队列的最大等待人数。
// 新容量不能小于当前排队人数，否则缩容会丢掉已取号客户的位置。
// 改完写回 Redis，重启后仍然沿用；写入失败时内存不变，避免与持久化值不一致。
func (s *Service) SetCapacity(ctx context.Context, capacity int) (QueueConfigView, error) {
	if capacity < 1 || capacity > maxCapacity {
		return QueueConfigView{}, domain.ErrInvalidInput
	}

	s.mu.Lock()
	var event Event
	defer func() {
		s.mu.Unlock()
		if event.Type != "" {
			s.publisher.Publish(event)
		}
	}()

	if capacity < s.normalQueue.Size() || capacity < s.vipQueue.Size() {
		return QueueConfigView{}, domain.ErrCapacityTooSmall
	}
	if s.capacityStore != nil {
		if err := s.capacityStore.Save(ctx, capacity); err != nil {
			return QueueConfigView{}, err
		}
	}

	s.cfg.Capacity = capacity
	s.normalQueue = resizeRing(s.normalQueue, capacity)
	s.vipQueue = resizeRing(s.vipQueue, capacity)
	event = s.snapshotEventLocked()
	return s.queueConfigLocked(), nil
}

// queueConfigLocked 组装配置视图，调用方必须持有锁。
func (s *Service) queueConfigLocked() QueueConfigView {
	return QueueConfigView{
		Capacity:      s.cfg.Capacity,
		HistoryLimit:  s.cfg.HistoryLimit,
		NormalWaiting: s.normalQueue.Size(),
		VipWaiting:    s.vipQueue.Size(),
	}
}

// restoreCapacityLocked 在启动时读回管理员上次设置的容量。
// 未设置过时沿用配置文件的值，调用方必须持有锁且队列尚未装数据。
func (s *Service) restoreCapacityLocked(ctx context.Context) error {
	if s.capacityStore == nil {
		return nil
	}
	saved, err := s.capacityStore.Load(ctx)
	if err != nil {
		return fmt.Errorf("restore capacity: %w", err)
	}
	if saved <= 0 || saved == s.cfg.Capacity {
		return nil
	}
	s.cfg.Capacity = saved
	s.normalQueue = newRingQueue(saved)
	s.vipQueue = newRingQueue(saved)
	return nil
}

// ticketView 把号票转成响应结构并补上窗口名。
// 内部指针不会被修改，等待秒数由号票的 CalledAt 与 CreatedAt 计算。
func (s *Service) ticketView(ticket *model.Ticket) *TicketView {
	if ticket == nil {
		return nil
	}
	windowName := ""
	if ticket.WindowID != nil {
		if window := s.windows[*ticket.WindowID]; window != nil {
			windowName = window.Name
		}
	}
	// 等待秒数只由时间戳计算，读路径不读 clock。
	// 读接口如果顺手取时钟，会污染注入的 Clock，让按步长推进的测试失真。
	// 等待中的票这里是 0，前端用 created_at 自己算已等待时长。
	view := TicketView{
		TicketNo:    ticket.TicketNo,
		Kind:        ticket.Kind,
		Status:      ticket.Status,
		Seq:         ticket.Seq,
		WaitSeconds: ticket.WaitSeconds(),
		InsertUsed:  ticket.InsertUsed,
		CreatedAt:   ticket.CreatedAt,
		CalledAt:    ticket.CalledAt,
		CompletedAt: ticket.CompletedAt,
	}
	result := toTicketView(&view, windowName)
	return &result
}

// snapshotLocked 组装快照，调用方必须持有锁。
// 列表都新建切片，调用方拿到后不会看到后续的队列变更。
func (s *Service) snapshotLocked() QueueSnapshot {
	snapshot := QueueSnapshot{
		Queues: QueueSnapshotQueues{
			Normal: QueueView{Waiting: s.normalQueue.Size(), Tickets: s.normalQueue.List()},
			VIP:    QueueView{Waiting: s.vipQueue.Size(), Tickets: s.vipQueue.List()},
		},
		Windows: make([]WindowView, 0, len(s.windows)),
		Stats:   StatsView{AvgWaitSeconds: s.avgWait, Served: s.completed},
		// 环形布局与队列内容在同一把锁下取值，前端各页面看到的是同一时刻的状态。
		Ring: RingSnapshot{
			Normal: toRingView(s.normalQueue),
			VIP:    toRingView(s.vipQueue),
		},
	}
	// 窗口在内存里用 map 存，快照按 id 升序输出。
	// 前端拿到稳定顺序后不会因 map 遍历而闪烁，也不依赖前端再排一次。
	ids := make([]uint, 0, len(s.windows))
	for id := range s.windows {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		window := s.windows[id]
		snapshot.Windows = append(snapshot.Windows, WindowView{
			ID:             window.ID,
			Name:           window.Name,
			State:          window.State,
			CurrentTicket:  window.CurrentTicket,
			AvgWaitSeconds: s.windowAvgWaitLocked(id),
		})
	}
	return snapshot
}

// nextVersionLocked 返回递增后的版本号，调用方必须持有锁。
// 客户端丢弃 version 小于等于当前值的事件，用来容忍广播乱序。
func (s *Service) nextVersionLocked() int64 {
	s.version++
	return s.version
}

// snapshotEventLocked 在锁内生成快照事件，由调用方解锁后发布。
// 事件在锁内取版本号与状态，保证顺序与内存变更一致。
func (s *Service) snapshotEventLocked() Event {
	return Event{
		Type:    EventQueueSnapshot,
		Version: s.nextVersionLocked(),
		Data:    s.snapshotLocked(),
	}
}
