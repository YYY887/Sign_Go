package checkin

import (
	"context"
	"strings"
	"time"

	domain "signweb/internal/domain/checkin"
)

func notificationTarget(settings domain.SMTPSettings, recipient string) (domain.SMTPSettings, bool) {
	if address := strings.TrimSpace(recipient); address != "" {
		settings.To = address
	}
	settings.To = strings.TrimSpace(settings.To)
	return settings, settings.Enabled && settings.To != ""
}

// notify sends a committed account event when a recipient is configured.
func (s *Service) notify(ctx context.Context, account domain.Account, event domain.Event) {
	settings, configured := notificationTarget(s.Settings().SMTP, account.EmailTo)
	if configured {
		s.sendNotification(ctx, settings, account, event)
	}
}

func (s *Service) sendNotification(ctx context.Context, settings domain.SMTPSettings, account domain.Account, event domain.Event) {
	// Delivery follows a committed operation, even if the browser disconnects.
	mailCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	content, sendErr := s.notifier.Send(mailCtx, settings, event)
	cancel()
	status, message := "sent", event.Action+"邮件已发送"
	if sendErr != nil {
		status, message = "failed", event.Action+"邮件发送失败："+sendErr.Error()
	}

	s.mu.Lock()
	next := s.copyState()
	s.addMailRecord(&next, account, event, settings.To, status, message, content)
	err := s.persist(next)
	s.mu.Unlock()
	if err != nil {
		s.logger.Error("邮件记录保存失败", "account_id", account.ID, "error", err)
	}
	s.logger.Info("邮件提醒完成", "account_id", account.ID, "action", event.Action, "status", status)
}
