package checkin

import (
	"context"
	"fmt"
	"strings"
	"time"

	domain "signweb/internal/domain/checkin"
)

// RecordAdminLogin saves a successful login and queues its email notification.
func (s *Service) RecordAdminLogin(ctx context.Context, ip, userAgent string) error {
	ip = loginDetail(ip, 64)
	userAgent = loginDetail(userAgent, 512)
	account := domain.Account{ID: "admin", Name: "管理员"}

	s.mu.Lock()
	next := s.copyState()
	event := s.addEvent(&next, account, "管理员登录", true, fmt.Sprintf("来源 IP：%s\nUser-Agent：%s", ip, userAgent))
	settings, configured := notificationTarget(s.state.Settings.SMTP, s.state.Settings.AdminEmail)
	if err := s.persist(next); err != nil {
		s.mu.Unlock()
		return fmt.Errorf("保存管理员登录记录: %w", err)
	}
	queued := configured && !s.closing
	if queued {
		s.notificationJobs.Add(1)
	}
	s.mu.Unlock()
	s.logger.Info("管理员登录成功", "event_id", event.ID)
	if queued {
		go func() {
			defer s.notificationJobs.Done()
			mailCtx, cancel := context.WithTimeout(s.notificationCtx, 30*time.Second)
			defer cancel()
			s.sendNotification(mailCtx, settings, account, event)
		}()
	}
	return nil
}

func loginDetail(value string, limit int) string {
	var cleaned strings.Builder
	count := 0
	for _, char := range strings.TrimSpace(value) {
		if count >= limit {
			break
		}
		if char < 32 || char == 127 {
			continue
		}
		cleaned.WriteRune(char)
		count++
	}
	if cleaned.Len() == 0 {
		return "未知"
	}
	return cleaned.String()
}
