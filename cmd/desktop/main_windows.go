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
	app "signweb/internal/application/checkin"
	"signweb/internal/infrastructure/desktopdata"
	"signweb/internal/infrastructure/mailer"
	"signweb/internal/infrastructure/persistence"
	"signweb/internal/infrastructure/school"
	"signweb/internal/infrastructure/windowsstartup"
	"signweb/internal/interfaces/desktop"
	"signweb/internal/interfaces/http/handler"
	webassets "signweb/web"
)

var version = "dev"
var commit = "unknown"

func main() {
	dataDir := flag.String("data-dir", "", "配置和 SQLite 所在目录；安装版默认用户数据目录")
	check := flag.Bool("check", false, "只验证配置、数据库和内嵌页面，不运行任何任务")
	initialize := flag.Bool("init", false, "根据已配置的 .env 创建空数据库，不覆盖已有数据")
	startInTray := flag.Bool("start-in-tray", false, "启动后收起到系统托盘")
	testNotification := flag.Bool("test-notification", false, "发送一条 Windows 测试通知")
	flag.Parse()
	if *testNotification {
		if err := desktop.TestNotification(context.Background()); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(*dataDir, *check, *initialize, *startInTray); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		if !*check && !*initialize {
			desktop.ShowError(err.Error())
		}
		os.Exit(1)
	}
}

func run(directory string, checkOnly, initialize, startInTray bool) error {
	if checkOnly && initialize {
		return fmt.Errorf("--check 和 --init 不能同时使用")
	}
	if directory == "" {
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		directory, err = config.DesktopDirectory(filepath.Dir(executable))
		if err != nil {
			return err
		}
	}
	if !checkOnly {
		created, err := desktopdata.Prepare(directory)
		if err != nil {
			return err
		}
		if created && initialize {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "initialized", "version": version})
		}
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
		return fmt.Errorf("无法写入用户数据目录的桌面日志: %w", err)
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
	api, err := handler.NewDesktop(service, logger)
	if err != nil {
		cancel()
		return err
	}
	assets, err := webassets.Assets()
	if err != nil {
		cancel()
		return err
	}
	startup, err := windowsstartup.New(cfg.Directory)
	if err != nil {
		cancel()
		return err
	}
	assetsHandler, err := desktop.NewHandler(ctx, desktop.WithStartup(api, startup, logger), assets)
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
			"authentication": "desktop", "dataDirectory": cfg.Directory,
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
		StartHidden:      startInTray,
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
					service.RunBackground(ctx, func(ctx context.Context, result app.ScheduledCheckinResult) {
						desktop.NotifyScheduledCheckin(ctx, logger, result)
					})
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
