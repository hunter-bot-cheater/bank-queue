// Package router 把 URL 绑定到中间件与 handler。
// 依赖由 cmd/server 创建后通过 Deps 传入，router 只负责接线。
package router

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"bank-queue/internal/admin"
	"bank-queue/internal/config"
	"bank-queue/internal/domain"
	"bank-queue/internal/middleware"
	"bank-queue/internal/queue"
	"bank-queue/internal/realtime"
	"bank-queue/internal/session"
	"bank-queue/internal/user"
	"bank-queue/internal/ws"
	"bank-queue/pkg/jwt"
	"bank-queue/pkg/response"
)

// Deps 是 router.New 需要的全部外部依赖。
// 用结构体传依赖，避免多个同类型参数写反时编译器发现不了。
// 缺任何一项都在 New 里直接报错，不让服务带着半套依赖启动。
type Deps struct {
	DB           *gorm.DB
	Redis        *redis.Client
	JWT          *jwt.Manager
	RateLimit    config.RateLimitConfig
	QueueService *queue.Service
	Login        config.LoginConfig
	Register     config.RegisterConfig
	Hub          *realtime.Hub
	WSOrigins    []string
}

// New 组装 HTTP 服务。
// 必需依赖在装配期一次校验，缺依赖时直接启动失败，避免运行期 nil panic。
func New(deps Deps) (*gin.Engine, error) {
	if deps.DB == nil {
		return nil, errors.New("router: database is required")
	}
	if deps.Redis == nil {
		return nil, errors.New("router: redis is required")
	}
	if deps.JWT == nil {
		return nil, errors.New("router: jwt manager is required")
	}
	if deps.Hub == nil {
		return nil, errors.New("router: hub is required")
	}

	// 两类限流在装配期构造一次，参数错误让服务起不来。
	loginLimit, err := middleware.RateLimit(deps.Redis, middleware.RateLimitConfig{
		Capacity: deps.RateLimit.Capacity,
		Rate:     deps.RateLimit.Rate,
		Bucket:   "auth",
	})
	if err != nil {
		return nil, err
	}
	refreshLimit, err := middleware.RateLimit(deps.Redis, middleware.RateLimitConfig{
		Capacity: deps.RateLimit.RefreshCapacity,
		Rate:     deps.RateLimit.RefreshRate,
		Bucket:   "refresh",
	})
	if err != nil {
		return nil, err
	}

	r := gin.New()
	// 不信任任何代理头。gin 默认信任全部代理，客户端可以伪造 X-Forwarded-For
	// 绕过按 IP 分桶的限流；本项目直接对外监听，不需要经过代理。
	// 将来放到 nginx 后面时，在这里改成只信任具体的内网网段。
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	r.Use(middleware.RequestID())
	installFallbacks(r)
	registerHealth(r, deps.DB)

	// 先建数据访问层，再建 service 与 handler。
	// 顺序与参考项目一致，跨模块以后注入其它 service 时也按这个方向接。
	userRepo := user.NewRepository(deps.DB)
	loginLocker := user.NewLoginLocker(deps.Redis)
	userService := user.NewServiceWithLock(userRepo, loginLocker, user.LoginPolicy{
		MaxFailures: deps.Login.MaxFailures,
		LockWindow:  deps.Login.LockWindow,
	}).WithRegisterPolicy(user.RegisterPolicy{
		VIPCode:    deps.Register.VIPCode,
		TellerCode: deps.Register.TellerCode,
		AdminCode:  deps.Register.AdminCode,
	})
	sessionService := session.NewService(deps.JWT, deps.Redis)
	userHandler := user.NewHandler(userService, sessionService)
	sessionHandler := session.NewHandler(sessionService)

	adminService := admin.NewService(admin.NewStore(deps.DB), sessionService)
	adminHandler := admin.NewHandler(adminService)

	if deps.QueueService == nil {
		return nil, errors.New("router: queue service is required")
	}
	queueHandler := queue.NewHandler(deps.QueueService)

	// 队列订阅公开，游客也能连；token 解析失败在 handler 里降级为游客。
	wsHandler := ws.NewQueueHandler(deps.Hub, deps.QueueService, deps.JWT, deps.WSOrigins)
	r.GET("/api/ws/queue", wsHandler.Queue)

	// 公开接口放前面，受保护接口按角色分组挂中间件。
	// 认证入口公开，但按 IP 限流挡住暴力尝试。
	api := r.Group("/api")
	api.POST("/register", loginLimit, userHandler.Register)
	api.POST("/login", loginLimit, userHandler.Login)
	// refresh 与 logout 凭 refresh token 工作，不能挂 JWTAuth。
	// 二者共用较宽的独立桶，避免前端刷新被登录限流挡住。
	api.POST("/auth/refresh", refreshLimit, sessionHandler.Refresh)
	api.POST("/auth/logout", refreshLimit, sessionHandler.Logout)

	// 队列服务由 main 创建并 Restore，router 只负责把依赖接到路由上。
	// JWTAuth 只验 token，LoadUser 再读一次库取当前角色与状态。
	// 拆成两步是为了让角色变更立即生效，同时保持中间件可组合。
	auth := api.Group("", middleware.JWTAuth(deps.JWT), middleware.LoadUser(userService))
	auth.GET("/users/me", userHandler.Me)

	// 队列快照与统计公开，游客也能看到排队情况。
	api.GET("/queue", queueHandler.Snapshot)
	api.GET("/queue/stats", queueHandler.Stats)
	// 循环队列的内部布局也是公开的：它只含号码，不含任何用户身份。
	api.GET("/queue/ring", queueHandler.Ring)
	api.GET("/queue/windows/:id/history", queueHandler.WindowHistory)

	// 取号与插队属于客户写操作，必须登录且角色为 normal 或 vip。
	customers := auth.Group("", middleware.RequireRoles(domain.RoleNormal, domain.RoleVIP))
	customers.POST("/tickets", queueHandler.TakeNumber)
	customers.GET("/tickets/mine", queueHandler.MyTicket)
	customers.POST("/tickets/:ticket_no/insert", queueHandler.Insert)

	// 叫号台只放行柜员与管理员。
	// 管理员兼有柜员能力，是为了演示时不用来回切账号。
	teller := auth.Group("/teller", middleware.RequireRoles(domain.RoleTeller, domain.RoleAdmin))
	teller.POST("/windows/:id/call", queueHandler.Call)
	teller.POST("/windows/:id/complete", queueHandler.Complete)
	teller.POST("/windows/:id/pause", queueHandler.Pause)
	teller.POST("/windows/:id/resume", queueHandler.Resume)

	// 窗口管理属于管理员。
	adminGroup := auth.Group("/admin", middleware.RequireRoles(domain.RoleAdmin))
	adminGroup.POST("/windows", queueHandler.AddWindow)
	adminGroup.GET("/windows", adminHandler.ListWindows)
	adminGroup.DELETE("/windows/:id", queueHandler.RemoveWindow)
	adminGroup.GET("/settings/queue", queueHandler.QueueConfig)
	adminGroup.PATCH("/settings/queue", queueHandler.SetCapacity)
	adminGroup.GET("/users", adminHandler.ListUsers)
	adminGroup.GET("/tickets", adminHandler.ListTickets)
	adminGroup.PATCH("/users/:id/role", adminHandler.UpdateRole)
	adminGroup.PATCH("/users/:id/status", adminHandler.UpdateStatus)

	return r, nil
}

// installFallbacks 把 404、405 与 panic 都转成统一 JSON。
// gin.New 不带默认恢复中间件，这里显式注册，避免框架默认返回纯文本导致前端拆包失败。
func installFallbacks(r *gin.Engine) {
	r.NoRoute(func(c *gin.Context) {
		response.ErrorWithCode(c, http.StatusNotFound, response.CodeNotFound, "接口不存在")
	})
	r.NoMethod(func(c *gin.Context) {
		response.ErrorWithCode(c, http.StatusMethodNotAllowed, response.CodeNotFound, "请求方法不支持")
	})
	r.Use(gin.CustomRecovery(func(c *gin.Context, _ any) {
		response.ErrorWithCode(c, http.StatusInternalServerError, response.CodeInternal, "服务内部错误")
	}))
}

// registerHealth 注册探活接口。
// 它不挂在 /api 组，避免被后续可能加入的业务中间件影响。
func registerHealth(r *gin.Engine, db *gorm.DB) {
	r.GET("/health", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil {
			response.ErrorWithCode(c, http.StatusServiceUnavailable, response.CodeInternal, "数据库连接不可用")
			return
		}
		if err := sqlDB.PingContext(c.Request.Context()); err != nil {
			response.ErrorWithCode(c, http.StatusServiceUnavailable, response.CodeInternal, "数据库连接不可用")
			return
		}
		response.OK(c, gin.H{"status": "ok"})
	})
}
