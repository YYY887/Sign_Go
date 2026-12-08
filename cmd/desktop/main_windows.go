package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"signweb/config"
	"signweb/internal/application/auth"
	app "signweb/internal/application/checkin"
	"signweb/internal/infrastructure/mailer"
	"signweb/internal/infrastructure/persistence"
	"signweb/internal/infrastructure/school"
	"signweb/internal/interfaces/desktop"
	"signweb/internal/interfaces/http/handler"
	webassets "signweb/web"
)

var version = "dev"
var commit = "unknown"

func main() {
	dataDir := flag.String("data-dir", "", "配置和 SQLite 所在目录；默认 EXE 目录")
	check := flag.Bool("check", false, "只验证配置、数据库和内嵌页面，不运行任何任务")
	initialize := flag.Bool("init", false, "根据已配置的 .env 创建空数据库，不覆盖已有数据")
	flag.Parse()
	if err := run(*dataDir, *check, *initialize); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		if !*check && !*initialize {
			desktop.ShowError(err.Error())
		}
		os.Exit(1)
	}
}

func run(directory string, checkOnly, initialize bool) error {
	if checkOnly && initialize {
		return fmt.Errorf("--check 和 --init 不能同时使用")
	}
	if directory == "" {
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		directory = filepath.Dir(executable)
	}
	load := config.LoadDesktop
	if initialize {
		load = config.LoadDesktopForInitialization
	}
	cfg, err := load(directory)
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(cfg.Directory, "desktop.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("无法写入桌面日志，请将程序放到有写入权限的目录: %w", err)
	}
	defer logFile.Close()
	logger := slog.New(slog.NewJSONHandler(logFile, nil))
	store, err := persistence.NewStore(cfg.DataFile, cfg.DataKey, cfg.InitialSettings)
	if err != nil {
		return fmt.Errorf("打开桌面数据库: %w", err)
	}
	defer store.Close()
	if initialize {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "initialized", "version": version})
	}
	ctx, cancel := context.WithCancel(context.Background())
	service, err := app.NewService(ctx, store, school.NewClient(cfg.SchoolBaseURL), mailer.Sender{}, logger, cfg.DefaultAutoRenew, cfg.DefaultRenewBeforeDays)
	if err != nil {
		cancel()
		return err
	}
	defer service.Close()
	loginCrypto, err := auth.NewLoginProtector()
	if err != nil {
		cancel()
		return err
	}
	api, err := handler.New(service, cfg.AdminPassword, "", logger, cfg.DataKey, loginCrypto)
	if err != nil {
		cancel()
		return err
	}
	assets, err := webassets.Assets()
	if err != nil {
		cancel()
		return err
	}
	assetsHandler, err := desktop.NewHandler(ctx, api.Routes(), assets)
	if err != nil {
		cancel()
		return err
	}
	var workers sync.WaitGroup
	var runtimeMu sync.RWMutex
	var runtimeCtx context.Context
	defer func() {
		cancel()
		workers.Wait()
		logger.Info("桌面应用已退出")
	}()
	if checkOnly {
		state := service.Snapshot()
		return json.NewEncoder(os.Stdout).Encode(map[string]any{
			"status": "ok", "version": version, "commit": commit, "accounts": len(state.Accounts), "events": len(state.Events),
			"mailHistory": len(state.MailHistory), "backgroundTasks": cfg.BackgroundTasks,
			"autoCheckin": state.Settings.AutoCheckin, "embeddedFrontend": true,
		})
	}
	tray, err := desktop.NewTray(logger)
	if err != nil {
		return err
	}
	defer func() {
		cancel()
		tray.Stop()
	}()
	return wails.Run(&options.App{
		Title: "SignHelpYou", Width: 1320, Height: 860, MinWidth: 760, MinHeight: 560,
		BackgroundColour: options.NewRGB(246, 248, 252),
		AssetServer:      &assetserver.Options{Handler: assetsHandler},
		OnStartup: func(wailsCtx context.Context) {
			runtimeMu.Lock()
			runtimeCtx = wailsCtx
			runtimeMu.Unlock()
			tray.Start(ctx, wailsCtx)
			logger.Info("桌面应用已启动", "version", version, "commit", commit, "database", cfg.DataFile, "background_tasks", cfg.BackgroundTasks)
			if cfg.BackgroundTasks {
				workers.Add(1)
				go func() {
					defer workers.Done()
					service.RunBackground(ctx)
				}()
			}
		},
		OnShutdown:    func(context.Context) { cancel() },
		OnBeforeClose: tray.BeforeClose,
		Windows: &windows.Options{
			WebviewUserDataPath: filepath.Join(cfg.Directory, "webview"), Theme: windows.Light,
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "e3462071-894d-46b9-9361-a187a839733c",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				runtimeMu.RLock()
				native := runtimeCtx
				runtimeMu.RUnlock()
				if native != nil {
					runtime.WindowUnminimise(native)
					runtime.WindowShow(native)
				}
			},
		},
	})
}
