package user

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

// Repository 抽象用户数据访问。
// service 只认接口，单元测试可以用内存实现，不需要启动 MySQL。
type Repository interface {
	Create(ctx context.Context, user *model.User) error
	FindByUsername(ctx context.Context, username string) (*model.User, error)
	FindByID(ctx context.Context, id uint) (*model.User, error)
}

// gormRepository 是 Repository 的 MySQL 实现。
// 所有查询都带 ctx，请求取消时数据库操作跟着取消。
type gormRepository struct {
	db *gorm.DB
}

// NewRepository 创建 GORM 实现。
// db 在装配期已经校验过，这里不再重复做 nil 判断。
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

// Create 插入用户。
// GORM 的 TranslateError 会把唯一键冲突转成 ErrDuplicatedKey，业务层不用认识 MySQL 错误码。
func (r *gormRepository) Create(ctx context.Context, user *model.User) error {
	err := r.db.WithContext(ctx).Create(user).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return domain.ErrUsernameTaken
	}
	return err
}

// FindByUsername 按登录名查用户。
// 记录不存在返回 nil 而不是错误，让 service 把「没查到」和「密码错」合并处理。
func (r *gormRepository) FindByUsername(ctx context.Context, username string) (*model.User, error) {
	var user model.User
	err := r.db.WithContext(ctx).Where("username = ?", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByID 按主键查用户。
// /users/me 用它取当前登录者资料，记录不存在时返回 nil。
func (r *gormRepository) FindByID(ctx context.Context, id uint) (*model.User, error) {
	var user model.User
	err := r.db.WithContext(ctx).First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}
