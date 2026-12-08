// Package checkin coordinates account management, scheduling, and check-in use cases.
package checkin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	domain "signweb/internal/domain/checkin"
)

// Repository persists the complete state atomically.
type Repository interface {
	Load(context.Context) (domain.State, error)
	Save(context.Context, domain.State) error
}

// School exposes the school operations needed by the service.
type School interface {
	CheckIn(context.Context, string, string) (string, error)
	Refresh(context.Context, string) (string, error)
	Profile(context.Context, string) (domain.Profile, error)
	ListRules(context.Context, string) ([]domain.RuleWindow, error)
	CanCheckIn(context.Context, string, string) (bool, error)
}

// Notifier sends an account event email.
type Notifier interface {
	Send(context.Context, domain.SMTPSettings, domain.Event) (*domain.MailContent, error)
}

// Service serializes state changes and user-triggered operations.
type Service struct {
	mu                sync.Mutex
	repo              Repository
	school            School
	notifier          Notifier
	logger            *slog.Logger
	state             domain.State
	accountOperations map[string]chan struct{}
	defaultAutoRenew  bool
	defaultRenewDays  int
	now               func() time.Time
	scheduleUpdates   chan struct{}
	notificationCtx   context.Context
	notificationStop  context.CancelFunc
	notificationJobs  sync.WaitGroup
	closing           bool
}

// NewService validates dependencies and loads persisted state.
func NewService(ctx context.Context, repo Repository, schoolClient School, notifier Notifier, logger *slog.Logger, autoRenew bool, renewDays int) (*Service, error) {
	if ctx == nil || repo == nil || schoolClient == nil || notifier == nil || logger == nil {
		return nil, errors.New("missing check-in dependency")
	}
	state, err := repo.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load application state: %w", err)
	}
	notificationCtx, notificationStop := context.WithCancel(ctx)
	return &Service{
		repo: repo, school: schoolClient, notifier: notifier, logger: logger, state: state,
		accountOperations: make(map[string]chan struct{}), defaultAutoRenew: autoRenew,
		defaultRenewDays: renewDays, now: time.Now, scheduleUpdates: make(chan struct{}, 1),
		notificationCtx: notificationCtx, notificationStop: notificationStop,
	}, nil
}

// Close cancels and joins asynchronous notifications before the repository closes.
func (s *Service) Close() {
	s.mu.Lock()
	s.closing = true
	s.notificationStop()
	s.mu.Unlock()
	s.notificationJobs.Wait()
}

// Snapshot returns a copy; callers must redact credentials before responding.
func (s *Service) Snapshot() domain.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.state
	result.Accounts = append([]domain.Account{}, result.Accounts...)
	result.Events = append([]domain.Event{}, result.Events...)
	result.MailHistory = append([]domain.MailRecord{}, result.MailHistory...)
	return result
}

func (s *Service) persist(next domain.State) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.Save(ctx, next); err != nil {
		return err
	}
	s.state = next
	return nil
}

func id() (string, error) {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func (s *Service) copyState() domain.State {
	next := s.state
	next.Accounts = append([]domain.Account(nil), next.Accounts...)
	next.Events = append([]domain.Event(nil), next.Events...)
	next.MailHistory = append([]domain.MailRecord(nil), next.MailHistory...)
	return next
}

func (s *Service) find(id string) int {
	for i, account := range s.state.Accounts {
		if account.ID == id {
			return i
		}
	}
	return -1
}

func (s *Service) saveRules(accountID, token string, rules []domain.RuleWindow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(accountID)
	if index < 0 || s.state.Accounts[index].Token != token || slices.Equal(s.state.Accounts[index].Rules, rules) {
		return nil
	}
	next := s.copyState()
	next.Accounts[index].Rules = append([]domain.RuleWindow(nil), rules...)
	if err := s.persist(next); err != nil {
		return err
	}
	s.logger.Info("学校签到规则已更新", "account_id", accountID, "rules", len(rules))
	return nil
}

// UpsertAccount creates or updates an account. An empty update token preserves the old token.
func (s *Service) UpsertAccount(ctx context.Context, accountID string, update AccountUpdate) (domain.Account, error) {
	account, event, err := s.saveAccountWithOperation(ctx, accountID, update)
	if err == nil && event != nil {
		s.notify(ctx, account, *event)
	}
	return account, err
}

func (s *Service) saveAccountWithOperation(ctx context.Context, accountID string, update AccountUpdate) (domain.Account, *domain.Event, error) {
	if accountID != "" {
		release, err := s.lockAccount(ctx, accountID)
		if err != nil {
			return domain.Account{}, nil, err
		}
		defer release()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	name := strings.TrimSpace(update.Name)
	if name == "" || len([]rune(name)) > 60 || strings.ContainsAny(name, "\r\n") {
		return domain.Account{}, nil, errors.New("账号名称不能为空且最多 60 字")
	}
	if update.RenewBeforeDays < 0 || update.RenewBeforeDays > 365 {
		return domain.Account{}, nil, errors.New("续期阈值必须在 0 到 365 天之间")
	}
	emailTo := strings.TrimSpace(update.EmailTo)
	if err := domain.ValidateRecipients(emailTo); err != nil {
		return domain.Account{}, nil, err
	}
	next := s.copyState()
	index := s.find(accountID)
	if accountID != "" && index < 0 {
		return domain.Account{}, nil, errors.New("账号不存在")
	}
	var account domain.Account
	if index >= 0 {
		account = next.Accounts[index]
	}
	period, err := updateCheckinPeriod(account.CheckinPeriod, update, s.now())
	if err != nil {
		return domain.Account{}, nil, err
	}
	account.CheckinPeriod = period
	rawToken := update.Token
	tokenChanged := false
	if accountID == "" {
		value, err := id()
		if err != nil {
			return domain.Account{}, nil, err
		}
		account.ID = value
		if rawToken == "" {
			return domain.Account{}, nil, errors.New("请输入 Token")
		}
	}
	if rawToken != "" {
		token, err := domain.NormalizeToken(rawToken)
		if err != nil {
			return domain.Account{}, nil, err
		}
		if token != account.Token {
			tokenChanged = true
			history := append([]domain.TokenRecord(nil), account.TokenHistory...)
			if len(history) == 0 && account.Token != "" {
				history = append(history, domain.TokenRecord{Token: account.Token, Action: "已有 Token"})
			}
			at := s.now()
			action := "手动更换"
			if index < 0 {
				action = "账号添加"
			}
			account.TokenHistory = append(history, domain.TokenRecord{Token: token, At: &at, Action: action})
			account.Token = token
			account.LastRenewDate = ""
			account.LastExpiryNoticeDate, account.LastExpiryNoticeKind = "", ""
			account.Nickname, account.Number, account.UserClass, account.AvatarURL = "", "", "", ""
			account.Rules = nil
			account.ProfileCheckedAt = nil
		}
	}
	account.Name, account.EmailTo = name, emailTo
	account.Enabled, account.AutoRenew, account.RenewBeforeDays = update.Enabled, update.AutoRenew, update.RenewBeforeDays
	if index >= 0 {
		next.Accounts[index] = account
	} else {
		next.Accounts = append(next.Accounts, account)
	}
	action := "账号已添加"
	if index >= 0 {
		action = "账号已更新"
	}
	message := action
	if tokenChanged {
		message = action + "；" + tokenStatus(account.Token, s.now())
	}
	event := s.addEvent(&next, account, action, true, message)
	if err := s.persist(next); err != nil {
		return domain.Account{}, nil, err
	}
	s.logger.Info("账号保存成功", "account_id", account.ID, "created", index < 0)
	if index < 0 || tokenChanged {
		return account, &event, nil
	}
	return account, nil, nil
}

// SyncProfile refreshes the saved nickname, number, class and avatar URL.
func (s *Service) SyncProfile(ctx context.Context, accountID string) (domain.Event, error) {
	release, err := s.lockAccount(ctx, accountID)
	if err != nil {
		return domain.Event{}, err
	}
	defer release()
	account, err := s.account(accountID)
	if err != nil {
		return domain.Event{}, err
	}
	profile, profileErr := s.school.Profile(ctx, account.Token)
	rules, rulesErr := s.school.ListRules(ctx, account.Token)
	return s.saveProfile(account, profile, profileErr, rules, rulesErr)
}

func (s *Service) saveProfile(account domain.Account, profile domain.Profile, profileErr error, rules []domain.RuleWindow, rulesErr error) (domain.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(account.ID)
	next := s.copyState()
	checked := s.now()
	next.Accounts[index].ProfileCheckedAt = &checked
	message := "学校头像和账号资料已更新"
	if profileErr == nil {
		if profile.Nickname != "" {
			next.Accounts[index].Nickname = profile.Nickname
		}
		if profile.Number != "" {
			next.Accounts[index].Number = profile.Number
		}
		if profile.UserClass != "" {
			next.Accounts[index].UserClass = profile.UserClass
		}
		if profile.AvatarURL != "" {
			next.Accounts[index].AvatarURL = profile.AvatarURL
		}
	} else {
		message = "学校资料读取失败：" + profileErr.Error()
	}
	if rulesErr == nil {
		next.Accounts[index].Rules = append([]domain.RuleWindow(nil), rules...)
	}
	event := s.addEvent(&next, account, "资料同步", profileErr == nil, message)
	if err := s.persist(next); err != nil {
		return domain.Event{}, err
	}
	s.logger.Info("学校资料同步完成", "account_id", account.ID, "success", profileErr == nil, "rules_success", rulesErr == nil)
	return event, nil
}

// DeleteAccount removes one account and leaves its historical events.
func (s *Service) DeleteAccount(ctx context.Context, accountID string) error {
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
	next := s.copyState()
	account := next.Accounts[index]
	next.Accounts = append(next.Accounts[:index], next.Accounts[index+1:]...)
	s.addEvent(&next, account, "账号已删除", true, "账号已删除")
	if err := s.persist(next); err != nil {
		return err
	}
	s.logger.Info("账号删除成功", "account_id", account.ID)
	return nil
}

// UpdateAutomation changes only the daily scheduling fields.
func (s *Service) UpdateAutomation(autoCheckin bool, checkinTime, renewTime string) error {
	checkinClock, err := time.Parse("15:04", checkinTime)
	if err != nil {
		return errors.New("签到时间必须为 HH:MM")
	}
	renewClock, err := time.Parse("15:04", renewTime)
	if err != nil {
		return errors.New("续期时间必须为 HH:MM")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	settings := s.state.Settings
	settings.AutoCheckin = autoCheckin
	settings.CheckinTime = checkinClock.Format("15:04")
	settings.RenewTime = renewClock.Format("15:04")
	if err := s.saveSettingsLocked(settings, "自动任务已保存"); err != nil {
		return err
	}
	select {
	case s.scheduleUpdates <- struct{}{}:
	default:
	}
	return nil
}

// UpdateMailSettings changes only SMTP delivery configuration.
func (s *Service) UpdateMailSettings(smtp domain.SMTPSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	settings := s.state.Settings
	if smtp.Password == "" {
		smtp.Password = settings.SMTP.Password
	}
	defaults := domain.DefaultState().Settings.SMTP
	if smtp.Port == 0 {
		smtp.Port = defaults.Port
	}
	if smtp.TLSMode == "" {
		smtp.TLSMode = defaults.TLSMode
	}
	if err := domain.ValidateSMTP(smtp); err != nil {
		return err
	}
	settings.SMTP = smtp
	return s.saveSettingsLocked(settings, "邮件配置已保存")
}

func (s *Service) saveSettingsLocked(settings domain.Settings, eventMessage string) error {
	next := s.copyState()
	next.Settings = settings
	s.addEvent(&next, domain.Account{ID: "system", Name: "系统"}, "设置已更新", true, eventMessage)
	if err := s.persist(next); err != nil {
		return err
	}
	s.logger.Info("管理设置已保存", "auto_checkin", settings.AutoCheckin, "checkin_time", settings.CheckinTime, "renew_time", settings.RenewTime, "smtp_enabled", settings.SMTP.Enabled)
	return nil
}

func (s *Service) addEvent(next *domain.State, account domain.Account, action string, success bool, message string) domain.Event {
	eventID, _ := id()
	if account.Token != "" {
		message = strings.ReplaceAll(message, account.Token, "***")
	}
	event := domain.Event{ID: eventID, At: s.now(), AccountID: account.ID, AccountName: account.Name, Action: action, Success: success, Message: message}
	next.Events = append([]domain.Event{event}, next.Events...)
	if len(next.Events) > 200 {
		next.Events = next.Events[:200]
	}
	return event
}

// CheckIn submits one account. Automatic calls are attempted at most once per local day.
func (s *Service) CheckIn(ctx context.Context, accountID string, automatic bool) (domain.Event, error) {
	return s.checkIn(ctx, accountID, checkinAttempt{automatic: automatic})
}

type checkinAttempt struct {
	automatic, batch                 bool
	ruleID, windowDate, checkedToken string
}

func (s *Service) checkIn(ctx context.Context, accountID string, attempt checkinAttempt) (domain.Event, error) {
	release, err := s.lockAccount(ctx, accountID)
	if err != nil {
		return domain.Event{}, err
	}
	defer release()
	account, err := s.account(accountID)
	if err != nil {
		return domain.Event{}, err
	}
	if attempt.checkedToken != "" && account.Token != attempt.checkedToken {
		return domain.Event{}, errors.New("规则校验后 Token 已更新，已跳过本次签到")
	}
	now := s.now()
	if attempt.automatic || attempt.batch {
		if !account.Enabled {
			return domain.Event{}, errors.New("账号已停用")
		}
		if period := account.CheckinPeriod.At(now); !period.Active() {
			if period.State == "pending" {
				return domain.Event{}, errors.New("签到期限尚未开始")
			}
			return domain.Event{}, errors.New("签到期限已结束")
		}
	}
	today := attempt.windowDate
	if today == "" {
		today = now.In(china()).Format(time.DateOnly)
	}
	if attempt.automatic && account.LastCheckinDate == today {
		return domain.Event{}, errors.New("今天已执行自动签到")
	}
	message, operationErr := s.school.CheckIn(ctx, account.Token, attempt.ruleID)
	if operationErr != nil {
		message = operationErr.Error()
	}
	event, err := s.saveCheckin(account, attempt.automatic, today, message, operationErr == nil)
	if err == nil {
		s.notify(ctx, account, event)
	}
	return event, err
}

func (s *Service) saveCheckin(account domain.Account, automatic bool, today, message string, success bool) (domain.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(account.ID)
	next := s.copyState()
	if automatic || success {
		next.Accounts[index].LastCheckinDate = today
	}
	next.Accounts[index].LastResult = strings.ReplaceAll(message, account.Token, "***")
	if success {
		now := s.now()
		next.Accounts[index].LastSuccessAt = &now
	}
	action := "手动签到"
	if automatic {
		action = "自动签到"
	}
	event := s.addEvent(&next, account, action, success, message)
	if err := s.persist(next); err != nil {
		return domain.Event{}, err
	}
	s.logger.Info("签到执行完成", "account_id", account.ID, "automatic", automatic, "success", success, "result", event.Message)
	return event, nil
}

// Renew refreshes a single token and persists its new value.
func (s *Service) Renew(ctx context.Context, accountID string, automatic bool) (domain.Event, error) {
	release, err := s.lockAccount(ctx, accountID)
	if err != nil {
		return domain.Event{}, err
	}
	defer release()
	account, err := s.account(accountID)
	if err != nil {
		return domain.Event{}, err
	}
	updated, operationErr := s.school.Refresh(ctx, account.Token)
	event, err := s.saveRenewal(account, automatic, updated, operationErr)
	if err == nil {
		s.notify(ctx, account, event)
	}
	return event, err
}

func (s *Service) saveRenewal(account domain.Account, automatic bool, updated string, operationErr error) (domain.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(account.ID)
	next := s.copyState()
	if automatic || operationErr == nil {
		next.Accounts[index].LastRenewDate = s.now().In(china()).Format("2006-01-02")
	}
	message := "Token 已更新"
	if operationErr != nil {
		message = operationErr.Error()
	} else {
		history := append([]domain.TokenRecord(nil), account.TokenHistory...)
		if len(history) == 0 && account.Token != "" {
			history = append(history, domain.TokenRecord{Token: account.Token, Action: "已有 Token"})
		}
		at := s.now()
		action := "手动续期"
		if automatic {
			action = "自动续期"
		}
		next.Accounts[index].TokenHistory = append(history, domain.TokenRecord{Token: updated, At: &at, Action: action})
		next.Accounts[index].Token = updated
		next.Accounts[index].LastExpiryNoticeDate = ""
		next.Accounts[index].LastExpiryNoticeKind = ""
	}
	action := "手动续期"
	if automatic {
		action = "自动续期"
	}
	event := s.addEvent(&next, account, action, operationErr == nil, message)
	if err := s.persist(next); err != nil {
		return domain.Event{}, err
	}
	s.logger.Info("Token 续期完成", "account_id", account.ID, "automatic", automatic, "success", operationErr == nil, "result", event.Message)
	return event, nil
}

// Tokens returns full credential versions for the authenticated admin endpoint.
func (s *Service) Tokens(accountID string) ([]domain.TokenRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(accountID)
	if index < 0 {
		return nil, errors.New("账号不存在")
	}
	account := s.state.Accounts[index]
	history := append([]domain.TokenRecord(nil), account.TokenHistory...)
	if len(history) == 0 && account.Token != "" {
		history = append(history, domain.TokenRecord{Token: account.Token, Action: "当前 Token"})
	}
	slices.Reverse(history)
	return history, nil
}

// CheckInAll attempts the eligible accounts sequentially and returns each result.
func (s *Service) CheckInAll(ctx context.Context) []domain.Event {
	accounts := s.Accounts()
	results := make([]domain.Event, 0, len(accounts))
	for _, account := range accounts {
		if ctx.Err() != nil {
			break
		}
		if !account.BatchCheckinAvailable(s.now()) {
			continue
		}
		event, err := s.checkIn(ctx, account.ID, checkinAttempt{batch: true})
		if err != nil {
			event = domain.Event{AccountID: account.ID, AccountName: account.Name, Action: "手动签到", Message: err.Error()}
		}
		results = append(results, event)
	}
	return results
}

// Tick handles renewal, expiry notices, and profile sync; check-in uses a separate daily timer.
func (s *Service) Tick(ctx context.Context) {
	snapshot := s.Snapshot()
	now := s.now().In(china())
	today, clock := now.Format("2006-01-02"), now.Format("15:04")
	if clock >= snapshot.Settings.RenewTime {
		for _, account := range snapshot.Accounts {
			if !account.AutoRenew || account.LastRenewDate == today {
				continue
			}
			expiry := domain.TokenExpiry(account.Token)
			if expiry == nil || expiry.Sub(now) > time.Duration(account.RenewBeforeDays)*24*time.Hour {
				continue
			}
			s.Renew(ctx, account.ID, true)
		}
	}

	for _, account := range s.Accounts() {
		if ctx.Err() != nil {
			return
		}
		if !account.Enabled || !snapshot.Settings.SMTP.Enabled {
			continue
		}
		if err := s.noticeExpiry(ctx, account.ID, now); err != nil {
			s.logger.Error("Token 有效期提醒未保存", "account_id", account.ID, "error", err)
		}
	}
	for _, account := range s.Accounts() {
		if ctx.Err() != nil {
			return
		}
		if !account.Enabled || (account.ProfileCheckedAt != nil && now.Sub(*account.ProfileCheckedAt) < 24*time.Hour) {
			continue
		}
		if _, err := s.SyncProfile(ctx, account.ID); err != nil {
			s.logger.Error("学校资料同步未保存", "account_id", account.ID, "error", err)
		}
	}
}

// ScheduleUpdates signals that the daily check-in timer must be recalculated.
func (s *Service) ScheduleUpdates() <-chan struct{} { return s.scheduleUpdates }

// NextCheckinAt returns the next configured Beijing-time check-in instant.
func (s *Service) NextCheckinAt(now time.Time) (time.Time, bool) {
	settings := s.Settings()
	if !settings.AutoCheckin {
		return time.Time{}, false
	}
	parsed, err := time.Parse("15:04", settings.CheckinTime)
	if err != nil {
		return time.Time{}, false
	}
	local := now.In(china())
	next := time.Date(local.Year(), local.Month(), local.Day(), parsed.Hour(), parsed.Minute(), 0, 0, china())
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next, true
}

// RunScheduledCheckin checks each eligible account once, in order, at the configured time.
func (s *Service) RunScheduledCheckin(ctx context.Context) {
	snapshot := s.Snapshot()
	if !snapshot.Settings.AutoCheckin {
		return
	}
	now := s.now().In(china())
	if now.Format("15:04") != snapshot.Settings.CheckinTime {
		return
	}
	for _, account := range s.Snapshot().Accounts {
		now = s.now().In(china())
		if ctx.Err() != nil {
			return
		}
		if !account.BatchCheckinAvailable(now) {
			continue
		}
		rules, err := s.school.ListRules(ctx, account.Token)
		if err != nil {
			s.logger.Warn("定时签到规则读取失败", "account_id", account.ID, "error", err)
			continue
		}
		if err := s.saveRules(account.ID, account.Token, rules); err != nil {
			s.logger.Error("学校签到规则未保存", "account_id", account.ID, "error", err)
		}
		for _, rule := range rules {
			windowDate := rule.WindowDate(now)
			alreadySucceeded := account.LastSuccessAt != nil && rule.ActiveAt(*account.LastSuccessAt) && rule.WindowDate(*account.LastSuccessAt) == windowDate
			if !rule.ActiveAt(now) || account.LastCheckinDate == windowDate || alreadySucceeded {
				continue
			}
			ready, err := s.school.CanCheckIn(ctx, account.Token, rule.ID)
			if err != nil {
				s.logger.Warn("定时签到状态读取失败", "account_id", account.ID, "rule_id", rule.ID, "error", err)
				continue
			}
			if ready {
				attempt := checkinAttempt{automatic: true, ruleID: rule.ID, windowDate: windowDate, checkedToken: account.Token}
				if _, err := s.checkIn(ctx, account.ID, attempt); err != nil {
					s.logger.Error("自动签到未执行", "account_id", account.ID, "rule_id", rule.ID, "error", err)
				}
				break
			}
		}
	}
}

// noticeExpiry sends at most one warning of each kind per Shanghai calendar day.
func (s *Service) noticeExpiry(ctx context.Context, accountID string, now time.Time) error {
	notice, err := s.recordExpiryNotice(accountID, now)
	if err == nil && notice != nil {
		s.sendNotification(ctx, notice.settings, notice.account, notice.event)
	}
	return err
}

type expiryNotice struct {
	settings domain.SMTPSettings
	account  domain.Account
	event    domain.Event
}

func (s *Service) recordExpiryNotice(accountID string, now time.Time) (*expiryNotice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(accountID)
	if index < 0 || !s.state.Accounts[index].Enabled {
		return nil, nil
	}
	account := s.state.Accounts[index]
	settings, configured := notificationTarget(s.state.Settings.SMTP, account.EmailTo)
	if !configured {
		return nil, nil
	}
	expiry := domain.TokenExpiry(account.Token)
	if expiry == nil || expiry.Sub(now) > 72*time.Hour {
		return nil, nil
	}
	kind := "Token 临期"
	if !expiry.After(now) {
		kind = "Token 已过期"
	}
	today := now.Format("2006-01-02")
	if account.LastExpiryNoticeDate == today && account.LastExpiryNoticeKind == kind {
		return nil, nil
	}
	next := s.copyState()
	next.Accounts[index].LastExpiryNoticeDate = today
	next.Accounts[index].LastExpiryNoticeKind = kind
	event := s.addEvent(&next, account, kind, false, tokenStatus(account.Token, now))
	if err := s.persist(next); err != nil {
		return nil, err
	}
	return &expiryNotice{settings: settings, account: account, event: event}, nil
}

func tokenStatus(token string, now time.Time) string {
	expiry := domain.TokenExpiry(token)
	if expiry == nil {
		return "Token 有效期未知"
	}
	when := expiry.In(china()).Format("2006-01-02 15:04 北京时间")
	if !expiry.After(now) {
		return "Token 已于 " + when + " 过期"
	}
	return "Token 将于 " + when + " 过期"
}

func china() *time.Location { return time.FixedZone("北京时间", 8*3600) }

// Defaults returns new-account automation defaults from startup configuration.
func (s *Service) Defaults() (bool, int) { return s.defaultAutoRenew, s.defaultRenewDays }
