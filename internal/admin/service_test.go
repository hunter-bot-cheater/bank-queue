package admin

import (
	"context"
	"errors"
	"testing"
	"time"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

type memoryStore struct {
	users   map[uint]*model.User
	tickets []model.Ticket
	windows []model.Window
	fail    bool
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		users: make(map[uint]*model.User),
		windows: []model.Window{
			{ID: 1, Name: "1号窗口", State: model.WindowIdle},
		},
	}
}

func (s *memoryStore) ListUsers(context.Context) ([]model.User, error) {
	result := make([]model.User, 0, len(s.users))
	for _, user := range s.users {
		result = append(result, *user)
	}
	return result, nil
}

// FindUserByID 返回副本，模拟 GORM 每次查询都新建对象。
func (s *memoryStore) FindUserByID(_ context.Context, id uint) (*model.User, error) {
	user := s.users[id]
	if user == nil {
		return nil, nil
	}
	copy := *user
	return &copy, nil
}

func (s *memoryStore) UpdateUser(_ context.Context, user *model.User) error {
	if s.fail {
		return errors.New("store failure")
	}
	copy := *user
	s.users[user.ID] = &copy
	return nil
}

func (s *memoryStore) ListTickets(context.Context, string, int) ([]model.Ticket, error) {
	return s.tickets, nil
}

func (s *memoryStore) ListWindows(context.Context) ([]model.Window, error) {
	return s.windows, nil
}

type spyRevoker struct {
	calls []uint
}

func (r *spyRevoker) RevokeAll(_ context.Context, userID uint) error {
	r.calls = append(r.calls, userID)
	return nil
}

func TestUpdateRoleAndRevoke(t *testing.T) {
	store := newMemoryStore()
	store.users[7] = &model.User{ID: 7, Username: "alice", Role: domain.RoleNormal, Status: domain.StatusActive}
	revoker := &spyRevoker{}
	service := NewService(store, revoker)

	view, err := service.UpdateRole(t.Context(), 1, 7, domain.RoleVIP)
	if err != nil {
		t.Fatalf("UpdateRole() error = %v", err)
	}
	if view.Role != domain.RoleVIP || store.users[7].Role != domain.RoleVIP {
		t.Fatalf("role not updated: %+v", view)
	}
	if len(revoker.calls) != 1 || revoker.calls[0] != 7 {
		t.Fatalf("RevokeAll calls = %v", revoker.calls)
	}

	if _, err := service.UpdateRole(t.Context(), 1, 7, "unknown"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("UpdateRole(unknown) error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.UpdateRole(t.Context(), 1, 99, domain.RoleVIP); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("UpdateRole(missing) error = %v, want ErrUserNotFound", err)
	}
}

func TestUpdateStatus(t *testing.T) {
	store := newMemoryStore()
	store.users[7] = &model.User{ID: 7, Username: "alice", Role: domain.RoleNormal, Status: domain.StatusActive}
	revoker := &spyRevoker{}
	service := NewService(store, revoker)

	view, err := service.UpdateStatus(t.Context(), 1, 7, domain.StatusDisabled)
	if err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if view.Status != domain.StatusDisabled {
		t.Fatalf("status = %s, want disabled", view.Status)
	}
	if len(revoker.calls) != 1 {
		t.Fatalf("disable should revoke sessions, calls = %v", revoker.calls)
	}

	if _, err := service.UpdateStatus(t.Context(), 1, 7, domain.StatusActive); err != nil {
		t.Fatalf("UpdateStatus(active) error = %v", err)
	}
	if len(revoker.calls) != 1 {
		t.Fatalf("enable should not revoke sessions, calls = %v", revoker.calls)
	}
	if _, err := service.UpdateStatus(t.Context(), 1, 7, "bad"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("UpdateStatus(bad) error = %v, want ErrInvalidInput", err)
	}
}

func TestUpdateRoleRollsBackOnError(t *testing.T) {
	store := newMemoryStore()
	store.users[7] = &model.User{ID: 7, Username: "alice", Role: domain.RoleNormal, Status: domain.StatusActive}
	store.fail = true
	service := NewService(store, &spyRevoker{})

	if _, err := service.UpdateRole(t.Context(), 1, 7, domain.RoleAdmin); err == nil {
		t.Fatal("UpdateRole() succeeded with failing store")
	}
	if store.users[7].Role != domain.RoleNormal {
		t.Fatal("role changed despite store failure")
	}
}

// TestCannotModifySelf 验证管理员不能修改自己的角色与状态。
// 允许的话一次误操作就会撤销自己的刷新链，系统可能直接失去最后一个管理员。
func TestCannotModifySelf(t *testing.T) {
	store := newMemoryStore()
	store.users[1] = &model.User{ID: 1, Username: "root", Role: domain.RoleAdmin, Status: domain.StatusActive}
	revoker := &spyRevoker{}
	service := NewService(store, revoker)

	if _, err := service.UpdateRole(t.Context(), 1, 1, domain.RoleNormal); !errors.Is(err, domain.ErrSelfModification) {
		t.Fatalf("UpdateRole(self) error = %v, want ErrSelfModification", err)
	}
	if _, err := service.UpdateStatus(t.Context(), 1, 1, domain.StatusDisabled); !errors.Is(err, domain.ErrSelfModification) {
		t.Fatalf("UpdateStatus(self) error = %v, want ErrSelfModification", err)
	}
	if len(revoker.calls) != 0 {
		t.Fatalf("self modification revoked sessions: %v", revoker.calls)
	}
	if store.users[1].Role != domain.RoleAdmin || store.users[1].Status != domain.StatusActive {
		t.Fatalf("admin account was modified: %+v", store.users[1])
	}
}

func TestListUsersAndTickets(t *testing.T) {
	store := newMemoryStore()
	store.users[7] = &model.User{ID: 7, Username: "alice", Role: domain.RoleNormal, Status: domain.StatusActive, CreatedAt: time.Now()}
	store.tickets = []model.Ticket{{TicketNo: "A0001"}}
	service := NewService(store, &spyRevoker{})

	users, err := service.ListUsers(t.Context())
	if err != nil || len(users) != 1 || users[0].Username != "alice" {
		t.Fatalf("ListUsers() = %+v, %v", users, err)
	}
	tickets, err := service.ListTickets(t.Context(), "", 0)
	if err != nil || len(tickets) != 1 {
		t.Fatalf("ListTickets() = %+v, %v", tickets, err)
	}
}
