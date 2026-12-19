package desktop

import (
	"context"
	"fmt"
	"log/slog"

	"signweb/internal/application/checkin"
	"signweb/internal/infrastructure/windowstoast"
)

// NotifyScheduledCheckin displays the results of a round in one Windows toast.
func NotifyScheduledCheckin(ctx context.Context, logger *slog.Logger, result checkin.ScheduledCheckinResult) {
	body := fmt.Sprintf("成功 %d 个，失败 %d 个，跳过 %d 个。详情可查看执行记录。", result.Succeeded, result.Failed, result.Skipped)
	if err := windowstoast.Show(ctx, "自动签到结果", body); err != nil && ctx.Err() == nil {
		logger.Warn("Windows 系统通知发送失败", "error", err)
	}
}

// TestNotification sends a local notification with demonstration text.
func TestNotification(ctx context.Context) error {
	return windowstoast.Show(ctx, "SignHelpYou 测试通知", "自动签到结果会在这里提醒。")
}
