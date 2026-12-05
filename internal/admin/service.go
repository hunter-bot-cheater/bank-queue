package admin

import (
	"context"
	"fmt"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

// Revoker 撤销某用户的全部刷新链。
// 接口定义在消费方，admin 不依赖 session 的具体实现。
type Revoker interface {
	RevokeAll(ctx context.Context, userID uint) error
}

// Service 提供管理端业务规则。
// 它不碰内存队列，避免管理操作绕过排队服务的一致性边界。
type Service struct {
	store   Store
	revoker Revoker
}

// NewService 创建管理服务。revoker 必填，禁用账号时必须能踢下线。
// 两个依赖都在装配期准备好，服务内部不重复判空。
func NewService(store Store, revoker Revoker) *Service {
	return &Service{store: store, revoker: revoker}
}

// ListUsers 返回全部用户。
// 密码哈希不在视图里，管理端也看不到明文密码。
func (s *Service) ListUsers(ctx context.Context) ([]UserView, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]UserView, 0, len(users))
	for i := range users {
		result = append(result, toUserView(&users[i]))
	}
	return result, nil
}

// UpdateRole 修改用户角色。
// 角色变更后 access token 不携带角色，下一次请求就能看到新权限。
// operatorID 是发起操作的管理员，禁止改自己的角色，避免把最后一个管理员降级。
func (s *Service) UpdateRole(ctx context.Context, operatorID, userID uint, role string) (*UserView, error) {
	if !domain.IsValidRole(role) {
		return nil, domain.ErrInvalidInput
	}
	if operatorID == userID {
		return nil, domain.ErrSelfModification
	}
	user, err := s.store.FindUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, domain.ErrUserNotFound
	}
	user.Role = role
	if err := s.store.UpdateUser(ctx, user); err != nil {
		return nil, err
	}
	// 降权或换角色时撤销旧链，避免前端缓存的 token 继续按旧权限操作。
	if err := s.revoker.RevokeAll(ctx, userID); err != nil {
		return nil, fmt.Errorf("revoke sessions after role change: %w", err)
	}
	view := toUserView(user)
	return &view, nil
}

// UpdateStatus 启用或禁用账号。
// 禁用时撤销全部刷新链，强制所有设备重新登录。
// 同样禁止操作自己：禁用自己会立即失去管理入口。
func (s *Service) UpdateStatus(ctx context.Context, operatorID, userID uint, status string) (*UserView, error) {
	if status != domain.StatusActive && status != domain.StatusDisabled {
		return nil, domain.ErrInvalidInput
	}
	if operatorID == userID {
		return nil, domain.ErrSelfModification
	}
	user, err := s.store.FindUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, domain.ErrUserNotFound
	}
	user.Status = status
	if err := s.store.UpdateUser(ctx, user); err != nil {
		return nil, err
	}
	if status == domain.StatusDisabled {
		if err := s.revoker.RevokeAll(ctx, userID); err != nil {
			return nil, fmt.Errorf("revoke sessions after disable: %w", err)
		}
	}
	view := toUserView(user)
	return &view, nil
}

// ListTickets 返回号票记录，供管理端核对历史。
// 查询条件由 handler 从 URL 参数解析，service 不做二次校验。
// 返回视图而不是模型，避免把 user_id 与 request_id 这类内部标识带到前端。
func (s *Service) ListTickets(ctx context.Context, businessDate string, limit int) ([]TicketRecordView, error) {
	tickets, err := s.store.ListTickets(ctx, businessDate, limit)
	if err != nil {
		return nil, err
	}
	result := make([]TicketRecordView, 0, len(tickets))
	for i := range tickets {
		result = append(result, toTicketRecordView(&tickets[i]))
	}
	return result, nil
}

// ListWindows 返回全部窗口。
// 结果直接来自数据库，可能比 WebSocket 快照略新。
func (s *Service) ListWindows(ctx context.Context) ([]model.Window, error) {
	return s.store.ListWindows(ctx)
}
