// Package admin 提供管理员对用户、号票与窗口的查询和修改能力。
// 它只读写数据库，不碰内存队列，避免管理操作绕过排队服务的一致性边界。
package admin

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"bank-queue/internal/model"
)

// Store 是管理端的数据访问边界。
// 每个方法都带 ctx，请求取消时数据库操作跟着取消。
type Store interface {
	ListUsers(ctx context.Context) ([]model.User, error)
	FindUserByID(ctx context.Context, id uint) (*model.User, error)
	UpdateUser(ctx context.Context, user *model.User) error
	ListTickets(ctx context.Context, businessDate string, limit int) ([]model.Ticket, error)
	ListWindows(ctx context.Context) ([]model.Window, error)
}

// gormStore 是 Store 的 MySQL 实现。
type gormStore struct {
	db *gorm.DB
}

// NewStore 创建 GORM 实现。
func NewStore(db *gorm.DB) Store {
	return &gormStore{db: db}
}

// ListUsers 返回全部用户，按 id 排序。
// 管理端列表不做分页，课程规模下数据量很小。
func (s *gormStore) ListUsers(ctx context.Context) ([]model.User, error) {
	var users []model.User
	err := s.db.WithContext(ctx).Order("id asc").Find(&users).Error
	return users, err
}

// FindUserByID 按主键查用户，不存在返回 nil。
func (s *gormStore) FindUserByID(ctx context.Context, id uint) (*model.User, error) {
	var user model.User
	err := s.db.WithContext(ctx).First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &user, err
}

// UpdateUser 按主键更新用户。
// 角色与状态都由 service 校验过，这里只负责持久化。
func (s *gormStore) UpdateUser(ctx context.Context, user *model.User) error {
	return s.db.WithContext(ctx).Save(user).Error
}

// ListTickets 按业务日期查号票，limit 为 0 时不限制条数。
// 按主键倒序返回，最新的记录排在最前面。
// 日期为空时不过滤，用于管理员翻查历史。
func (s *gormStore) ListTickets(ctx context.Context, businessDate string, limit int) ([]model.Ticket, error) {
	var tickets []model.Ticket
	query := s.db.WithContext(ctx).Order("id desc")
	if businessDate != "" {
		query = query.Where("business_date = ?", businessDate)
	}
	if limit > 0 {
		query = query.Limit(limit)
	}
	err := query.Find(&tickets).Error
	return tickets, err
}

// ListWindows 返回全部窗口。
// 与排队模块的窗口快照共用同一张表。
func (s *gormStore) ListWindows(ctx context.Context) ([]model.Window, error) {
	var windows []model.Window
	err := s.db.WithContext(ctx).Order("id asc").Find(&windows).Error
	return windows, err
}
