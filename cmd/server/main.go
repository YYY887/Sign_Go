package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"signweb/config"
	"signweb/internal/application/auth"
	app "signweb/internal/application/checkin"
	"signweb/internal/infrastructure/mailer"
	"signweb/internal/infrastructure/persistence"
	"signweb/internal/infrastructure/school"
	"signweb/internal/interfaces/http/handler"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("配置无效", "error", err)
		os.Exit(1)
	}
	store, err := persistence.NewStore(cfg.DataFile, cfg.DataKey, cfg.InitialSettings)
	if err != nil {
		logger.Error("数据库启动失败", "error", err)
		os.Exit(1)
	}
	defer store.Close()
	service, err := app.NewService(context.Background(), store, school.NewClient(cfg.SchoolBaseURL), mailer.Sender{}, logger, cfg.DefaultAutoRenew, cfg.DefaultRenewBeforeDays)
	if err != nil {
		logger.Error("服务启动失败", "error", err)
		os.Exit(1)
	}
	defer service.Close()
	initial := service.Snapshot()
	logger.Info("自动任务已加载", "accounts", len(initial.Accounts), "auto_checkin", initial.Settings.AutoCheckin, "checkin_time", initial.Settings.CheckinTime, "renew_time", initial.Settings.RenewTime, "smtp_enabled", initial.Settings.SMTP.Enabled)
	loginCrypto, err := auth.NewLoginProtector()
	if err != nil {
		logger.Error("登录加密启动失败", "error", err)
		os.Exit(1)
	}
	web, err := handler.New(service, cfg.AdminPassword, cfg.WebDist, logger, cfg.DataKey, loginCrypto)
	if err != nil {
		logger.Error("HTTP 启动失败", "error", err)
		os.Exit(1)
	}
	server := &http.Server{Addr: cfg.Addr, Handler: web.Routes(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 3 * time.Minute, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	backgroundDone := make(chan struct{})
	go func() {
		defer close(backgroundDone)
		service.RunBackground(ctx, nil)
	}()
	defer func() {
		stop()
		<-backgroundDone
	}()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	logger.Info("签到管理服务已启动", "addr", cfg.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("HTTP 服务失败", "error", err)
		os.Exit(1)
	}
}
