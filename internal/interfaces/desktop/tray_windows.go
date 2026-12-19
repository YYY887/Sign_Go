package desktop

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/getlantern/systray"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed tray.ico
var trayIcon []byte

// Tray owns the native notification icon and the distinction between hiding the
// window and explicitly exiting the application.
type Tray struct {
	logger  *slog.Logger
	ready   atomic.Bool
	exiting atomic.Bool
	start   sync.Once
	started atomic.Bool
	readyCh chan struct{}
	done    chan struct{}
}

// NewTray constructs the Windows tray adapter without starting native UI.
func NewTray(logger *slog.Logger) (*Tray, error) {
	if logger == nil {
		return nil, errors.New("missing tray logger")
	}
	return &Tray{logger: logger, readyCh: make(chan struct{}), done: make(chan struct{})}, nil
}

// Start creates a separate, thread-bound Windows message loop for the tray. The
// Wails context controls the window; lifetime controls cleanup of this loop.
func (t *Tray) Start(lifetime, native context.Context) {
	t.start.Do(func() {
		t.started.Store(true)
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			defer close(t.done)
			systray.Run(func() {
				systray.SetIcon(trayIcon)
				systray.SetTooltip("SignHelpYou · 关闭窗口后继续后台运行")
				open := systray.AddMenuItem("打开主窗口", "显示 SignHelpYou")
				hide := systray.AddMenuItem("收起到托盘", "后台任务继续运行")
				testNotification := systray.AddMenuItem("测试系统通知", "发送一条 Windows 通知")
				systray.AddSeparator()
				quit := systray.AddMenuItem("退出程序", "停止本机任务并退出")
				t.ready.Store(true)
				close(t.readyCh)
				t.logger.Info("系统托盘已就绪")
				go func() {
					for {
						select {
						case <-lifetime.Done():
							systray.Quit()
							return
						case <-open.ClickedCh:
							wailsruntime.WindowShow(native)
							wailsruntime.WindowUnminimise(native)
						case <-hide.ClickedCh:
							wailsruntime.WindowHide(native)
						case <-testNotification.ClickedCh:
							if err := TestNotification(lifetime); err != nil && lifetime.Err() == nil {
								t.logger.Warn("Windows 测试通知发送失败", "error", err)
								ShowError("测试通知发送失败，请在 Windows 设置中检查 SignHelpYou 的通知权限。")
							}
						case <-quit.ClickedCh:
							t.exiting.Store(true)
							wailsruntime.Quit(native)
							return
						}
					}
				}()
			}, func() { t.ready.Store(false) })
		}()
	})
}

// BeforeClose hides the window once the tray is ready. The explicit tray exit
// action bypasses this behavior; tray initialization failure also allows exit.
func (t *Tray) BeforeClose(ctx context.Context) bool {
	if t.ready.Load() && !t.exiting.Load() {
		wailsruntime.WindowHide(ctx)
		t.logger.Info("窗口已收起到托盘")
		return true
	}
	return false
}

// Stop removes the icon and waits for its message loop after lifetime cancellation.
func (t *Tray) Stop() {
	if !t.started.Load() {
		return
	}
	select {
	case <-t.readyCh:
		systray.Quit()
	case <-t.done:
		return
	case <-time.After(3 * time.Second):
		t.logger.Error("托盘初始化超时，应用继续退出")
		return
	}
	select {
	case <-t.done:
	case <-time.After(3 * time.Second):
		t.logger.Error("托盘退出超时")
	}
}
