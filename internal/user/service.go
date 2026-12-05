package user

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"regexp"
	"time"

	"golang.org/x/crypto/bcrypt"

	"bank-queue/internal/domain"
	"bank-queue/internal/model"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

// LoginPolicy 描述登录失败锁定阈值与时间窗口。
type LoginPolicy struct {
	MaxFailures int
	LockWindow  time.Duration
}

// RegisterPolicy 保存三种特殊角色的邀请口令。
// 普通客户不需要口令，VIP、柜员、管理员各用一串独立口令。
// 口令由 router 从配置注入，服务只负责比对，不读环境变量。
type RegisterPolicy struct {
	VIPCode    string
	TellerCode string
	AdminCode  string
}

// Service 处理注册与登录的业务规则。
// 它只依赖 Repository，密码哈希也在这里完成，handler 不接触 bcrypt。
type Service struct {
	repo     Repository
	locker   LoginLocker
	policy   LoginPolicy
	register RegisterPolicy
}

// NewService 创建不带登录锁定的用户服务。
// 测试与不需要锁定的场景用它，装配期传入 locker 时用 NewServiceWithLock。
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// NewServiceWithLock 创建带登录失败锁定的用户服务。
// locker 与 policy 都在装配期准备好，服务内部不再判断空值。
func NewServiceWithLock(repo Repository, locker LoginLocker, policy LoginPolicy) *Service {
	return &Service{repo: repo, locker: locker, policy: policy}
}

// WithRegisterPolicy 注入注册邀请口令并返回自身，便于在装配处链式书写。
// 运行期只读，不提供修改入口，避免口令在服务运行中被改写。
func (s *Service) WithRegisterPolicy(policy RegisterPolicy) *Service {
	s.register = policy
	return s
}

// Register 创建新用户。
// 校验在写库之前完成，重复用户名由数据库唯一索引兜底并返回哨兵错误。
// 角色决定了账号能做什么，必须先按口令确认，再落库。
func (s *Service) Register(ctx context.Context, req RegisterRequest) (*model.User, error) {
	if !validUsername(req.Username) || !validPassword(req.Password) {
		return nil, domain.ErrInvalidInput
	}

	// 普通客户免口令，VIP、柜员、管理员凭各自口令注册。
	// 角色不合法与口令错误返回同一个哨兵，调用方无法据此判断哪种角色存在。
	role, err := s.resolveRole(req.Role, req.InviteCode)
	if err != nil {
		return nil, err
	}

	// bcrypt 把盐和哈希一起写进结果。
	// 同一个密码每次得到不同字符串，登录时用 CompareHashAndPassword 校验。
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := &model.User{
		Username:     req.Username,
		PasswordHash: string(hash),
		Role:         role,
		Status:       domain.StatusActive,
	}
	// 用户名唯一性最终由数据库索引兜住。
	// 并发注册同名时，repository 把唯一键冲突转成 ErrUsernameTaken。
	if err := s.repo.Create(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// resolveRole 把请求里的角色与口令换成允许写入库的最终角色。
// Role 为空按普通客户处理，旧客户端不传该字段时行为与之前一致。
// 配置里对应口令为空时一律拒绝，防止漏配配置后开放高权限注册。
func (s *Service) resolveRole(role string, code string) (string, error) {
	if role == "" {
		return domain.RoleNormal, nil
	}

	var expected string
	switch role {
	case domain.RoleNormal:
		// 普通客户不带口令，显式传了口令也不影响结果。
		return domain.RoleNormal, nil
	case domain.RoleVIP:
		expected = s.register.VIPCode
	case domain.RoleTeller:
		expected = s.register.TellerCode
	case domain.RoleAdmin:
		expected = s.register.AdminCode
	default:
		return "", domain.ErrInviteCodeInvalid
	}

	if expected == "" || !codeEqual(code, expected) {
		return "", domain.ErrInviteCodeInvalid
	}
	return role, nil
}

// codeEqual 先取摘要再定长比较，避免按长度与逐字节提前返回泄露口令信息。
// 直接比较字符串会在第一个不同的字符处退出，攻击者能靠耗时逐位试探。
func codeEqual(got string, want string) bool {
	sumGot := sha256.Sum256([]byte(got))
	sumWant := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(sumGot[:], sumWant[:]) == 1
}

// Login 校验用户名与密码。
// 用户不存在和密码错误都返回同一个哨兵，避免泄露账号是否存在。
func (s *Service) Login(ctx context.Context, req LoginRequest) (*model.User, error) {
	if !validUsername(req.Username) || req.Password == "" {
		return nil, domain.ErrInvalidInput
	}

	// 锁定检查放在查库之前。账号被锁时连密码都不校验，
	// 避免攻击者靠响应时间差判断账号是否存在。
	if s.locker != nil {
		failures, err := s.locker.Failures(ctx, req.Username)
		if err != nil {
			return nil, err
		}
		if failures >= s.policy.MaxFailures {
			return nil, domain.ErrUserLocked
		}
	}

	user, err := s.repo.FindByUsername(ctx, req.Username)
	if err != nil {
		return nil, err
	}
	if user == nil {
		s.recordFailure(ctx, req.Username)
		return nil, domain.ErrInvalidCredentials
	}
	if user.Status != domain.StatusActive {
		return nil, domain.ErrUserDisabled
	}
	// 用户不存在与密码错误共用同一个哨兵。
	// 这样登录接口不会暴露账号是否被注册过。
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		s.recordFailure(ctx, req.Username)
		return nil, domain.ErrInvalidCredentials
	}
	if s.locker != nil {
		if err := s.locker.Clear(ctx, req.Username); err != nil {
			return nil, err
		}
	}
	return user, nil
}

// recordFailure 累加失败次数，锁定启用时才生效。
// Redis 故障时只记日志，仍返回统一的凭证错误，不向调用方泄露依赖状态。
func (s *Service) recordFailure(ctx context.Context, username string) {
	if s.locker == nil {
		return
	}
	if _, err := s.locker.RecordFailure(ctx, username, s.policy.LockWindow); err != nil {
		slog.WarnContext(ctx, "record login failure", "error", err)
	}
}

// Me 按主键读取当前登录者资料。
// token 里的 userID 由中间件写入 context，这里只负责查库与转换。
func (s *Service) Me(ctx context.Context, userID uint) (*model.User, error) {
	return s.repo.FindByID(ctx, userID)
}

// Lookup 返回用户当前的角色与状态，供权限中间件使用。
// 每次请求读库，角色调整后无需等 token 过期即可生效。
func (s *Service) Lookup(ctx context.Context, userID uint) (string, string, bool, error) {
	found, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return "", "", false, err
	}
	if found == nil {
		return "", "", false, nil
	}
	return found.Role, found.Status, true, nil
}

// validUsername 判断登录名格式。
// 只允许英文字母、数字与下划线，长度 3 到 32，避免特殊字符带来的转义与展示问题。
func validUsername(username string) bool {
	return usernamePattern.MatchString(username)
}

// validPassword 判断密码长度。
// 8 字节下限挡住弱密码，72 字节上限与 bcrypt 的分块长度一致。
func validPassword(password string) bool {
	return len(password) >= 8 && len(password) <= 72
}
