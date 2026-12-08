package checkin

import (
	"context"
	"errors"
	"time"

	domain "signweb/internal/domain/checkin"
)

// AccountUpdate contains the editable account settings. Nil CheckinDays preserves the period.
type AccountUpdate struct {
	Name, Token, EmailTo string
	Enabled, AutoRenew   bool
	RenewBeforeDays      int
	CheckinDays          *int
	RestartCheckinPeriod bool
}

func updateCheckinPeriod(current domain.CheckinPeriod, update AccountUpdate, now time.Time) (domain.CheckinPeriod, error) {
	if update.CheckinDays == nil {
		if update.RestartCheckinPeriod {
			return current, errors.New("请填写要重新计时的签到天数")
		}
		return current, nil
	}
	days := *update.CheckinDays
	if days < 0 || days > domain.MaxCheckinDays {
		return current, errors.New("签到天数必须在 1 到 3650 天之间，0 表示永久")
	}
	if days == 0 {
		return domain.CheckinPeriod{}, nil
	}
	if !update.RestartCheckinPeriod && current.Days == days && !current.StartsAt.IsZero() {
		return current, nil
	}
	return domain.CheckinPeriod{Days: days, StartsAt: now.UTC()}, nil
}

// SetAccountEnabled enables or pauses the account while preserving its configured period.
func (s *Service) SetAccountEnabled(ctx context.Context, accountID string, enabled bool) error {
	release, err := s.lockAccount(ctx, accountID)
	if err != nil {
		return err
	}
	defer release()
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(accountID)
	if index < 0 {
		return errors.New("账号不存在")
	}
	if s.state.Accounts[index].Enabled == enabled {
		return nil
	}
	next := s.copyState()
	account := &next.Accounts[index]
	account.Enabled = enabled
	action := "账号已停用"
	if enabled {
		action = "账号已启用"
	}
	s.addEvent(&next, *account, action, true, action)
	if err := s.persist(next); err != nil {
		return err
	}
	s.logger.Info(action, "account_id", accountID)
	return nil
}

func (s *Service) account(accountID string) (domain.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(accountID)
	if index < 0 {
		return domain.Account{}, errors.New("账号不存在")
	}
	return s.state.Accounts[index], nil
}

// lockAccount serializes changes for one account without blocking reads or other accounts.
func (s *Service) lockAccount(ctx context.Context, accountID string) (func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		done, busy := s.accountOperations[accountID]
		if !busy {
			done = make(chan struct{})
			s.accountOperations[accountID] = done
			s.mu.Unlock()
			return func() {
				s.mu.Lock()
				delete(s.accountOperations, accountID)
				close(done)
				s.mu.Unlock()
			}, nil
		}
		s.mu.Unlock()

		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
