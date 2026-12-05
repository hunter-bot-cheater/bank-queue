// Command server 启动排队叫号系统的 HTTP 服务。
// 入口只做装配：读配置、建依赖、跑迁移、组装路由、监听端口。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/config"
	"bank-queue/internal/model"
	"bank-queue/internal/queue"
	"bank-queue/internal/realtime"
	"bank-queue/internal/router"
	"bank-queue/pkg/jwt"
)

// main 只负责设置日志与决定退出码。
// 装配放在 run 里，这样 defer 能正常执行，进程不会因为中途 os.Exit 跳过清理。
func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

// run 按固定顺序装配依赖：配置、数据库、Redis、JWT、Hub、排队服务、路由。
// 顺序不能随意调换，后面的依赖都要用到前面的产物；任何一步失败都返回 error。
func run() error {
	// 配置在最早阶段读取，后面所有依赖都按这份配置构造。
	// 读取失败时直接返回，避免带着半套配置启动到一半才出错。
	cfg, err := config.Load(configPath())
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	gin.SetMode(cfg.Server.Mode)

	// 数据库与 Redis 都是 router 的必需依赖。
	// 这里失败就直接返回，不让服务进入半可用状态。
	db, err := config.InitDB(cfg.Database)
	if err != nil {
		return fmt.Errorf("init database: %w", err)
	}
	// InitRedis 内部会 Ping 一次，配置错误在这里暴露。
	// refresh 登记依赖 Redis，连不上时直接返回，不做降级放行。
	rdb, err := config.InitRedis(cfg.Redis)
	if err != nil {
		return fmt.Errorf("init redis: %w", err)
	}
	defer func() {
		if err := rdb.Close(); err != nil {
			slog.Error("close redis", "error", err)
		}
	}()

	// 四张表一次迁移，避免漏表导致第一个业务请求才报错。
	// 表结构变化先在这里体现，后续需要精确控制时再迁移到独立命令。
	if err := db.AutoMigrate(&model.User{}, &model.Ticket{}, &model.Window{}, &model.WindowLog{}); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}

	jwtManager, err := jwt.NewManager(cfg.JWT.Secret, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)
	if err != nil {
		return fmt.Errorf("init jwt manager: %w", err)
	}

	// 首次启动时建四个默认窗口。
	// FirstOrCreate 靠名字唯一索引兜住重复启动，已有窗口不会被覆盖状态。
	for _, name := range []string{"1号窗口", "2号窗口", "3号窗口", "4号窗口"} {
		if err := db.FirstOrCreate(&model.Window{Name: name, State: model.WindowIdle},
			model.Window{Name: name}).Error; err != nil {
			return fmt.Errorf("seed window %s: %w", name, err)
		}
	}

	// Hub 先于队列服务创建，领域事件通过窄接口转发，queue 包不依赖 realtime。
	hub := realtime.NewHub()
	defer hub.CloseAll()

	// 排队服务在装配期建好并从库里重建当天状态。
	// 这里用带超时的 context，不复用任何请求上下文。
	queueService, err := queue.NewService(
		queue.ServiceConfig{Capacity: cfg.Queue.Capacity, HistoryLimit: cfg.Queue.HistoryLimit},
		queue.NewClock(),
		queue.NewStore(db),
		queue.NewSequencer(rdb),
		queue.NewHubPublisher(hub),
	)
	if err != nil {
		return fmt.Errorf("init queue service: %w", err)
	}
	// 容量被管理员改过时存在 Redis 里，Restore 之前注入才能读回来。
	queueService.WithCapacityStore(queue.NewRedisCapacityStore(rdb))
	restoreCtx, cancelRestore := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelRestore()
	if err := queueService.Restore(restoreCtx); err != nil {
		return fmt.Errorf("restore queue state: %w", err)
	}

	engine, err := router.New(router.Deps{
		DB:           db,
		Redis:        rdb,
		JWT:          jwtManager,
		RateLimit:    cfg.RateLimit,
		QueueService: queueService,
		Login:        cfg.Login,
		Register:     cfg.Register,
		Hub:          hub,
		WSOrigins:    cfg.WS.Origins,
	})
	if err != nil {
		return fmt.Errorf("build router: %w", err)
	}

	// Go 默认没有读与写超时，慢客户端可以长期占住连接不放。
	server := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           engine,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 监听放在 goroutine 里，主流程等待退出信号或监听失败。
	// 监听失败必须走 channel 传回来，否则进程会停在等信号上不动。
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("server started", "addr", cfg.Server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			stop()
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-serverErr:
		return fmt.Errorf("listen and serve: %w", err)
	}

	// 退出时给在途请求十秒收尾时间。
	// 超时后仍未结束的连接由 HTTP server 强制关闭。
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	slog.Info("server stopped")
	return nil
}

// configPath 返回配置文件路径。
// 环境变量优先，默认值使用相对路径，方便在项目根目录直接 go run。
func configPath() string {
	path := os.Getenv("BANK_QUEUE_CONFIG")
	if path == "" {
		return "config/config.yaml"
	}
	return path
}
