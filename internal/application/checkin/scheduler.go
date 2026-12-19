package checkin

import (
	"context"
	"sync"
	"time"

	domain "signweb/internal/domain/checkin"
)

// ScheduledCheckinResult contains the account counts from one automatic run.
type ScheduledCheckinResult struct {
	Succeeded, Failed, Skipped int
	inWindow                   bool
}

// RunBackground runs maintenance and daily check-in until cancelled. The
// optional callback receives one result from a completed check-in round.
func (s *Service) RunBackground(ctx context.Context, onCheckin func(context.Context, ScheduledCheckinResult)) {
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		s.runMaintenance(ctx)
	}()
	go func() {
		defer workers.Done()
		s.runCheckinSchedule(ctx, onCheckin)
	}()
	workers.Wait()
}

func (s *Service) runMaintenance(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	if ctx.Err() != nil {
		return
	}
	s.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Tick(ctx)
		}
	}
}

func (s *Service) runCheckinSchedule(ctx context.Context, onCheckin func(context.Context, ScheduledCheckinResult)) {
	updates := s.ScheduleUpdates()
	var lastRun, timerFiredAt time.Time
	for {
		if ctx.Err() != nil {
			return
		}
		now := s.now()
		next, enabled := s.NextCheckinAt(now)
		if !enabled {
			select {
			case <-ctx.Done():
				return
			case <-updates:
				continue
			}
		}
		// Re-evaluate the most recent slot on startup and after a timer wake.
		// Each account still needs to be inside that slot's school rule window.
		latest := next.AddDate(0, 0, -1)
		if latest.After(lastRun) {
			lastRun = latest
			result := s.runScheduledCheckin(ctx, latest)
			completed := result.Succeeded + result.Failed
			scheduledRun := latest.Equal(timerFiredAt) || now.Truncate(time.Minute).Equal(latest)
			if onCheckin != nil && ctx.Err() == nil &&
				((scheduledRun && completed+result.Skipped > 0) || (result.inWindow && completed > 0)) {
				onCheckin(ctx, result)
			}
			continue
		}
		timer := time.NewTimer(next.Sub(s.now()))
		s.logger.Info("下一次自动签到已安排", "at", next)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-updates:
			timer.Stop()
		case <-timer.C:
			timerFiredAt = next
		}
	}
}

// ScheduleUpdates signals that the daily check-in timer must be recalculated.
func (s *Service) ScheduleUpdates() <-chan struct{} { return s.scheduleUpdates }

// NextCheckinAt returns the next configured Beijing-time check-in instant.
func (s *Service) NextCheckinAt(now time.Time) (time.Time, bool) {
	settings := s.Settings()
	parsed, err := time.Parse("15:04", settings.CheckinTime)
	if !settings.AutoCheckin || err != nil {
		return time.Time{}, false
	}
	local := now.In(china())
	next := time.Date(local.Year(), local.Month(), local.Day(), parsed.Hour(), parsed.Minute(), 0, 0, china())
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next, true
}

func (s *Service) runScheduledCheckin(ctx context.Context, scheduledAt time.Time) (result ScheduledCheckinResult) {
	now := s.now()
	settings := s.Settings()
	if ctx.Err() != nil || now.Before(scheduledAt) || !settings.AutoCheckin || settings.CheckinTime != scheduledAt.In(china()).Format("15:04") {
		return result
	}
	s.logger.Info("开始检查自动签到", "scheduled_at", scheduledAt, "started_at", now)
	var submitted int
	defer func() {
		s.logger.Info("自动签到检查结束", "scheduled_at", scheduledAt, "submitted", submitted,
			"succeeded", result.Succeeded, "failed", result.Failed, "skipped", result.Skipped)
	}()
accounts:
	for _, account := range s.Accounts() {
		if ctx.Err() != nil {
			return result
		}
		if !account.BatchCheckinAvailable(s.now()) {
			result.Skipped++
			continue
		}
		rules, err := s.school.ListRules(ctx, account.Token)
		if err != nil {
			s.logger.Warn("定时签到规则读取失败", "account_id", account.ID, "error", err)
			result.Failed++
			continue
		}
		if err := s.saveRules(account.ID, account.Token, rules); err != nil {
			s.logger.Error("学校签到规则未保存", "account_id", account.ID, "error", err)
		}
		var statusFailed bool
		for _, rule := range rules {
			if !rule.SameWindow(scheduledAt, s.now()) {
				continue
			}
			result.inWindow = true
			if alreadyCheckedIn(account, rule, scheduledAt) {
				continue
			}
			ready, err := s.school.CanCheckIn(ctx, account.Token, rule.ID)
			if err != nil {
				s.logger.Warn("定时签到状态读取失败", "account_id", account.ID, "rule_id", rule.ID, "error", err)
				statusFailed = true
				continue
			}
			if ready {
				attempt := checkinAttempt{automatic: true, rule: &rule, scheduledAt: scheduledAt, checkedToken: account.Token}
				event, err := s.checkIn(ctx, account.ID, attempt)
				if err != nil {
					s.logger.Warn("自动签到未执行", "account_id", account.ID, "rule_id", rule.ID, "error", err)
					result.Failed++
				} else {
					submitted++
					if event.Success {
						result.Succeeded++
					} else {
						result.Failed++
					}
				}
				continue accounts
			}
		}
		if statusFailed {
			result.Failed++
		} else {
			result.Skipped++
		}
	}
	return result
}

func alreadyCheckedIn(account domain.Account, rule domain.RuleWindow, scheduledAt time.Time) bool {
	return account.LastCheckinDate == rule.WindowDate(scheduledAt) ||
		(account.LastSuccessAt != nil && rule.SameWindow(scheduledAt, *account.LastSuccessAt))
}
