package checkin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	domain "signweb/internal/domain/checkin"
)

// SendTestMail sends a message using the saved SMTP configuration and records its result.
func (s *Service) SendTestMail(ctx context.Context, recipient string) (domain.MailRecord, error) {
	recipient = strings.TrimSpace(recipient)
	if err := domain.ValidateRecipients(recipient); err != nil {
		return domain.MailRecord{}, err
	}
	s.mu.Lock()
	settings := s.state.Settings.SMTP
	adminEmail := s.state.Settings.AdminEmail
	s.mu.Unlock()
	if !settings.Enabled {
		return domain.MailRecord{}, errors.New("请先启用并保存 SMTP 邮件提醒")
	}
	if recipient != "" {
		settings.To = recipient
	} else if strings.TrimSpace(settings.To) == "" {
		settings.To = adminEmail
	}
	if strings.TrimSpace(settings.To) == "" {
		return domain.MailRecord{}, errors.New("请填写测试收件邮箱或配置默认收件邮箱")
	}
	if err := domain.ValidateSMTP(settings); err != nil {
		return domain.MailRecord{}, err
	}
	account := domain.Account{ID: "system", Name: "系统"}
	event := domain.Event{At: s.now(), AccountID: account.ID, AccountName: account.Name, Action: "测试邮件", Success: true, Message: "这是一封 SignHelpYou 测试邮件。"}
	mailCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	content, mailErr := s.notifier.Send(mailCtx, settings, event)
	cancel()
	status, message := "sent", "测试邮件已发送"
	if mailErr != nil {
		status, message = "failed", "测试邮件发送失败："+mailErr.Error()
	}
	s.mu.Lock()
	next := s.copyState()
	s.addEvent(&next, account, "测试邮件", mailErr == nil, message)
	record := s.addMailRecord(&next, account, event, settings.To, status, message, content)
	if err := s.persist(next); err != nil {
		s.mu.Unlock()
		return domain.MailRecord{}, fmt.Errorf("保存测试邮件结果: %w", err)
	}
	s.mu.Unlock()
	s.logger.Info("测试邮件完成", "record_id", record.ID, "success", mailErr == nil)
	return record, nil
}
