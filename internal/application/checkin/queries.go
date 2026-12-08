package checkin

import (
	"time"

	domain "signweb/internal/domain/checkin"
)

// Accounts returns the saved accounts in display order.
func (s *Service) Accounts() []domain.Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Account{}, s.state.Accounts...)
}

// Settings returns the current configuration for internal use.
func (s *Service) Settings() domain.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Settings
}

// Events returns the newest execution records.
func (s *Service) Events() []domain.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Event{}, s.state.Events...)
}

// MailHistory returns the newest mail delivery records.
func (s *Service) MailHistory() []domain.MailRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.MailRecord{}, s.state.MailHistory...)
}

// Overview summarizes saved accounts and contains the records shown on the dashboard.
type Overview struct {
	AccountCount, EnabledCount, SignedToday, ExpiringCount int
	BatchCheckinAvailableCount                             int
	AsOf                                                   time.Time
	Accounts                                               []domain.Account
	Events                                                 []domain.Event
	AutoCheckin                                            bool
	CheckinTime                                            string
}

// Overview returns one consistent dashboard view with bounded account and activity previews.
func (s *Service) Overview(accountLimit, activityLimit int) Overview {
	s.mu.Lock()
	accounts := append([]domain.Account{}, s.state.Accounts...)
	events := s.state.Events[:min(max(0, activityLimit), len(s.state.Events))]
	result := Overview{
		AccountCount: len(accounts),
		Accounts:     accounts[:min(max(0, accountLimit), len(accounts))],
		Events:       append([]domain.Event{}, events...),
		AutoCheckin:  s.state.Settings.AutoCheckin,
		CheckinTime:  s.state.Settings.CheckinTime,
	}
	s.mu.Unlock()

	location := china()
	now := s.now()
	result.AsOf = now
	today := now.In(location)
	for _, account := range accounts {
		if account.Enabled {
			result.EnabledCount++
		}
		if account.BatchCheckinAvailable(now) {
			result.BatchCheckinAvailableCount++
		}
		if account.LastSuccessAt != nil {
			success := account.LastSuccessAt.In(location)
			if success.Year() == today.Year() && success.YearDay() == today.YearDay() {
				result.SignedToday++
			}
		}
		if expiry := domain.TokenExpiry(account.Token); expiry != nil && expiry.Sub(now) <= 72*time.Hour {
			result.ExpiringCount++
		}
	}
	return result
}
