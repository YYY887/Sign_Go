package checkin

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	domain "signweb/internal/domain/checkin"
)

type memoryRepo struct{ state domain.State }

func (r *memoryRepo) Load(context.Context) (domain.State, error)       { return r.state, nil }
func (r *memoryRepo) Save(_ context.Context, state domain.State) error { r.state = state; return nil }

type fakeSchool struct {
	token            string
	checkins, renews int
	profiles         int
	profile          domain.Profile
	profileErr       error
	renewErr         error
	rules            []domain.RuleWindow
	canCheckin       bool
	lastRuleID       string
	statusCalls      int
	failure          bool
}

func (f *fakeSchool) CheckIn(_ context.Context, _, ruleID string) (string, error) {
	f.checkins++
	f.lastRuleID = ruleID
	if f.failure {
		return "", fmt.Errorf("不在签到时间")
	}
	return "测试规则：签到成功", nil
}
func (f *fakeSchool) Refresh(context.Context, string) (string, error) {
	f.renews++
	return f.token, f.renewErr
}
func (f *fakeSchool) Profile(context.Context, string) (domain.Profile, error) {
	f.profiles++
	return f.profile, f.profileErr
}
func (f *fakeSchool) ListRules(context.Context, string) ([]domain.RuleWindow, error) {
	return f.rules, nil
}
func (f *fakeSchool) CanCheckIn(context.Context, string, string) (bool, error) {
	f.statusCalls++
	return f.canCheckin, nil
}

type fakeNotifier struct {
	sent       int
	recipients []string
	events     []domain.Event
}

func (n *fakeNotifier) Send(_ context.Context, cfg domain.SMTPSettings, event domain.Event) (*domain.MailContent, error) {
	n.sent++
	n.recipients = append(n.recipients, cfg.To)
	n.events = append(n.events, event)
	return &domain.MailContent{From: cfg.From, Subject: event.Action, Text: event.Message}, nil
}

func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func jwt(expiry time.Time) string {
	return "a." + base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, expiry.Unix()))) + ".z"
}

func TestTickRenewsThenChecksInOnceAndEmailsBothResults(t *testing.T) {
	now := time.Date(2026, 12, 2, 22, 0, 0, 0, time.FixedZone("CST", 8*3600))
	initial := domain.DefaultState()
	initial.Settings.AutoCheckin = true
	initial.Settings.SMTP.Enabled = true
	initial.Settings.SMTP.To = "default@example.com"
	initial.Accounts = []domain.Account{{ID: "one", Name: "测试账号", Token: jwt(now.Add(24 * time.Hour)), Enabled: true, AutoRenew: true, RenewBeforeDays: 3}}
	repo := &memoryRepo{state: initial}
	school := &fakeSchool{token: jwt(now.Add(100 * 24 * time.Hour)), rules: []domain.RuleWindow{{ID: "rule-7", Start: "21:00", End: "23:00"}}, canCheckin: true}
	notifier := &fakeNotifier{}
	service, err := NewService(context.Background(), repo, school, notifier, testLogger(), true, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	service.Tick(context.Background())
	service.Tick(context.Background())
	if school.checkins != 0 {
		t.Fatal("maintenance tick performed a check-in")
	}
	service.runScheduledCheckin(context.Background(), now)
	service.runScheduledCheckin(context.Background(), now)
	if school.renews != 1 || school.checkins != 1 || school.lastRuleID != "rule-7" || notifier.sent != 2 || notifier.events[0].Action != "自动续期" || notifier.events[1].Action != "自动签到" {
		t.Fatalf("renew=%d checkin=%d mail=%d", school.renews, school.checkins, notifier.sent)
	}
	if repo.state.Accounts[0].Token != school.token || repo.state.Accounts[0].LastCheckinDate != "2026-12-02" {
		t.Fatal("state was not persisted")
	}
}

func TestFailedCheckInSendsFailureMail(t *testing.T) {
	initial := domain.DefaultState()
	initial.Settings.SMTP.Enabled = true
	initial.Settings.SMTP.To = "default@example.com"
	initial.Accounts = []domain.Account{{ID: "one", Name: "测试账号", Token: "test-token", Enabled: true}}
	repo := &memoryRepo{state: initial}
	school := &fakeSchool{failure: true}
	notifier := &fakeNotifier{}
	service, err := NewService(context.Background(), repo, school, notifier, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.CheckIn(context.Background(), "one", false)
	if err != nil || result.Success || notifier.sent != 1 || notifier.events[0].Success || notifier.events[0].Action != "手动签到" {
		t.Fatalf("result=%+v err=%v mail=%d", result, err, notifier.sent)
	}
}

func TestPerAccountMailOverridesDefaultAndCreatesVisibleEvents(t *testing.T) {
	initial := domain.DefaultState()
	initial.Settings.SMTP.Enabled = true
	initial.Settings.SMTP.To = "default@example.com"
	initial.Accounts = []domain.Account{
		{ID: "one", Name: "账号一", Token: "token-one", EmailTo: "one@example.com", Enabled: true},
		{ID: "two", Name: "账号二", Token: "token-two", Enabled: true},
	}
	repo := &memoryRepo{state: initial}
	notifier := &fakeNotifier{}
	service, err := NewService(context.Background(), repo, &fakeSchool{}, notifier, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"one", "two"} {
		result, err := service.CheckIn(context.Background(), id, false)
		if err != nil || !result.Success {
			t.Fatalf("check-in %s: %+v %v", id, result, err)
		}
	}
	if len(notifier.recipients) != 2 || notifier.recipients[0] != "one@example.com" || notifier.recipients[1] != "default@example.com" {
		t.Fatalf("recipients: %v", notifier.recipients)
	}
	if len(repo.state.Events) != 4 || repo.state.Events[0].Action != "邮件提醒" || !repo.state.Events[0].Success {
		t.Fatalf("events: %+v", repo.state.Events)
	}
}

func TestProfileSyncPersistsAvatarAndNickname(t *testing.T) {
	initial := domain.DefaultState()
	initial.Accounts = []domain.Account{{ID: "one", Name: "自定义备注", Token: "test-token", Enabled: true}}
	repo := &memoryRepo{state: initial}
	school := &fakeSchool{profile: domain.Profile{Nickname: "学校昵称", Number: "2026001", UserClass: "一班", AvatarURL: "https://example.com/avatar.png"}, rules: []domain.RuleWindow{{ID: "r1", Name: "晚归", Start: "21:00", End: "23:00"}}}
	service, err := NewService(context.Background(), repo, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	event, err := service.SyncProfile(context.Background(), "one")
	if err != nil || !event.Success {
		t.Fatalf("sync result=%+v err=%v", event, err)
	}
	account := repo.state.Accounts[0]
	if account.Nickname != "学校昵称" || account.Number != "2026001" || account.UserClass != "一班" || account.AvatarURL != "https://example.com/avatar.png" || account.ProfileCheckedAt == nil || len(account.Rules) != 1 || account.Rules[0].Start != "21:00" {
		t.Fatalf("profile not saved: %+v", account)
	}
	if school.profiles != 1 || repo.state.Events[0].Action != "资料同步" {
		t.Fatalf("profile event missing: %+v", repo.state.Events)
	}
}

func TestAccountAndRenewalMailNeverContainToken(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, china())
	initial := domain.DefaultState()
	initial.Settings.SMTP.Enabled = true
	initial.Settings.SMTP.To = "default@example.com"
	repo := &memoryRepo{state: initial}
	notifier := &fakeNotifier{}
	school := &fakeSchool{token: jwt(now.Add(30 * 24 * time.Hour))}
	service, err := NewService(context.Background(), repo, school, notifier, testLogger(), true, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	oldToken := jwt(now.Add(48 * time.Hour))
	account, err := service.UpsertAccount(context.Background(), "", AccountUpdate{
		Name: "测试账号", Token: oldToken, EmailTo: "owner@example.com", Enabled: true, AutoRenew: true, RenewBeforeDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Renew(context.Background(), account.ID, false); err != nil {
		t.Fatal(err)
	}
	if len(notifier.events) != 2 || notifier.events[0].Action != "账号已添加" || notifier.events[1].Action != "手动续期" {
		t.Fatalf("events: %+v", notifier.events)
	}
	history, err := service.Tokens(account.ID)
	if err != nil || len(history) != 2 || history[0].Token != school.token || history[0].Action != "手动续期" || history[1].Token != oldToken {
		t.Fatalf("token history: %+v %v", history, err)
	}
	for _, event := range notifier.events {
		if strings.Contains(event.Message, oldToken) || strings.Contains(event.Message, school.token) || notifier.recipients[0] != "owner@example.com" {
			t.Fatalf("unsafe mail: %+v", event)
		}
	}
}

func TestRenewalBackfillsLegacyTokenAndDoesNotExposeFailedRefresh(t *testing.T) {
	initial := domain.DefaultState()
	initial.Accounts = []domain.Account{{ID: "legacy", Name: "旧账号", Token: "old-token", Enabled: true}}
	repo := &memoryRepo{state: initial}
	school := &fakeSchool{token: "new-token"}
	service, err := NewService(context.Background(), repo, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Renew(context.Background(), "legacy", false); err != nil {
		t.Fatal(err)
	}
	history, err := service.Tokens("legacy")
	if err != nil || len(history) != 2 || history[0].Token != "new-token" || history[1].Token != "old-token" || history[1].At != nil {
		t.Fatalf("legacy token history: %+v %v", history, err)
	}
	school.renewErr = errors.New("学校拒绝")
	if _, err := service.Renew(context.Background(), "legacy", false); err != nil {
		t.Fatal(err)
	}
	history, err = service.Tokens("legacy")
	if err != nil || len(history) != 2 {
		t.Fatalf("failed refresh changed history: %+v %v", history, err)
	}
}

func TestFailedRenewalSendsFailureMail(t *testing.T) {
	initial := domain.DefaultState()
	initial.Settings.SMTP.Enabled = true
	initial.Settings.SMTP.To = "default@example.com"
	initial.Accounts = []domain.Account{{ID: "one", Name: "账号", Token: "private-token", Enabled: true}}
	repo := &memoryRepo{state: initial}
	notifier := &fakeNotifier{}
	school := &fakeSchool{renewErr: errors.New("续期被拒绝")}
	service, err := NewService(context.Background(), repo, school, notifier, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	event, err := service.Renew(context.Background(), "one", true)
	if err != nil || event.Success || len(notifier.events) != 1 || notifier.events[0].Success || notifier.events[0].Action != "自动续期" {
		t.Fatalf("renewal: %+v %v; mail: %+v", event, err, notifier.events)
	}
}

func TestExpiryMailDeduplicatesAndResetsAfterTokenChange(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, china())
	initial := domain.DefaultState()
	initial.Settings.SMTP.Enabled = true
	initial.Settings.SMTP.To = "default@example.com"
	initial.Accounts = []domain.Account{{ID: "one", Name: "账号", Token: jwt(now.Add(48 * time.Hour)), Enabled: true}}
	repo := &memoryRepo{state: initial}
	notifier := &fakeNotifier{}
	service, err := NewService(context.Background(), repo, &fakeSchool{}, notifier, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	if err := service.noticeExpiry(context.Background(), "one", now); err != nil {
		t.Fatal(err)
	}
	if err := service.noticeExpiry(context.Background(), "one", now); err != nil {
		t.Fatal(err)
	}
	if len(notifier.events) != 1 || notifier.events[0].Action != "Token 临期" {
		t.Fatalf("notice events: %+v", notifier.events)
	}
	account, err := service.UpsertAccount(context.Background(), "one", AccountUpdate{
		Name: "账号", Token: jwt(now.Add(-time.Hour)), Enabled: true, RenewBeforeDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if account.LastExpiryNoticeDate != "" {
		t.Fatal("expiry notice marker not reset")
	}
	if err := service.noticeExpiry(context.Background(), "one", now); err != nil {
		t.Fatal(err)
	}
	if len(notifier.events) != 3 || notifier.events[2].Action != "Token 已过期" {
		t.Fatalf("notice after update: %+v", notifier.events)
	}
}

func TestScheduledCheckInChecksRuleAndStatusOnlyAtTime(t *testing.T) {
	now := time.Date(2026, 12, 1, 20, 0, 0, 0, china())
	initial := domain.DefaultState()
	initial.Settings.AutoCheckin = true
	initial.Settings.CheckinTime = "21:45"
	initial.Accounts = []domain.Account{{ID: "one", Name: "账号", Token: "test-token", Enabled: true}}
	repo := &memoryRepo{state: initial}
	school := &fakeSchool{rules: []domain.RuleWindow{{ID: "late-rule", Start: "21:30:00", End: "23:00:00"}}}
	service, err := NewService(context.Background(), repo, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	scheduled := time.Date(2026, 12, 1, 21, 45, 0, 0, china())
	service.runScheduledCheckin(context.Background(), scheduled)
	if school.checkins != 0 || school.statusCalls != 0 {
		t.Fatal("called school status before configured time")
	}
	now = time.Date(2026, 12, 1, 21, 30, 0, 0, china())
	service.runScheduledCheckin(context.Background(), scheduled)
	if school.checkins != 0 || school.statusCalls != 0 {
		t.Fatal("checked status before configured time")
	}
	now = time.Date(2026, 12, 1, 21, 45, 0, 0, china())
	service.runScheduledCheckin(context.Background(), scheduled)
	if school.checkins != 0 || school.statusCalls != 1 {
		t.Fatal("submitted before school allowed check-in")
	}
	school.canCheckin = true
	now = time.Date(2026, 12, 2, 21, 45, 0, 0, china())
	service.runScheduledCheckin(context.Background(), scheduled.AddDate(0, 0, 1))
	service.runScheduledCheckin(context.Background(), scheduled.AddDate(0, 0, 1))
	if school.checkins != 1 || school.lastRuleID != "late-rule" || repo.state.Accounts[0].LastCheckinDate != "2026-12-02" || len(repo.state.Accounts[0].Rules) != 1 || repo.state.Accounts[0].Rules[0].Start != "21:30:00" {
		t.Fatalf("unexpected automatic check-in: calls=%d rule=%s date=%s", school.checkins, school.lastRuleID, repo.state.Accounts[0].LastCheckinDate)
	}
}

func TestNextCheckinAtReschedulesWhenSettingsChange(t *testing.T) {
	initial := domain.DefaultState()
	initial.Settings.AutoCheckin = true
	service, err := NewService(context.Background(), &memoryRepo{state: initial}, &fakeSchool{}, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 21, 0, 0, 0, china())
	next, enabled := service.NextCheckinAt(now)
	if !enabled || next.Format("2006-01-02 15:04") != "2026-12-01 22:00" {
		t.Fatalf("next schedule: %v, enabled=%v", next, enabled)
	}
	next, _ = service.NextCheckinAt(time.Date(2026, 12, 1, 22, 0, 0, 0, china()))
	if next.Format("2006-01-02 15:04") != "2026-12-02 22:00" {
		t.Fatalf("timer repeated on the same day: %v", next)
	}
	if err := service.UpdateAutomation(true, "23:15", initial.Settings.RenewTime); err != nil {
		t.Fatal(err)
	}
	select {
	case <-service.ScheduleUpdates():
	default:
		t.Fatal("settings did not wake the timer")
	}
	next, _ = service.NextCheckinAt(now)
	if next.Format("2006-01-02 15:04") != "2026-12-01 23:15" {
		t.Fatalf("changed schedule not applied: %v", next)
	}
}

func TestCrossMidnightRuleDoesNotSubmitTwice(t *testing.T) {
	now := time.Date(2026, 12, 1, 23, 45, 0, 0, china())
	initial := domain.DefaultState()
	initial.Settings.AutoCheckin = true
	initial.Settings.CheckinTime = "00:15"
	initial.Accounts = []domain.Account{{ID: "one", Name: "账号", Token: "test-token", Enabled: true}}
	repo := &memoryRepo{state: initial}
	school := &fakeSchool{rules: []domain.RuleWindow{{ID: "overnight", Start: "23:30", End: "01:00"}}, canCheckin: true}
	service, err := NewService(context.Background(), repo, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	scheduled := time.Date(2026, 12, 2, 0, 15, 0, 0, china())
	service.runScheduledCheckin(context.Background(), scheduled)
	if school.checkins != 0 {
		t.Fatal("submitted before configured after-midnight time")
	}
	now = time.Date(2026, 12, 2, 0, 15, 0, 0, china())
	service.runScheduledCheckin(context.Background(), scheduled)
	service.runScheduledCheckin(context.Background(), scheduled)
	if school.checkins != 1 || repo.state.Accounts[0].LastCheckinDate != "2026-12-01" {
		t.Fatalf("cross-midnight duplicate: calls=%d date=%s", school.checkins, repo.state.Accounts[0].LastCheckinDate)
	}
}

func TestManualSuccessDuringOvernightWindowPreventsAutomaticDuplicate(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 45, 0, 0, china())
	manualAt := now.Add(-15 * time.Minute)
	initial := domain.DefaultState()
	initial.Settings.AutoCheckin = true
	initial.Settings.CheckinTime = "00:45"
	initial.Accounts = []domain.Account{{ID: "one", Name: "账号", Token: "test-token", Enabled: true, LastCheckinDate: "2026-12-02", LastSuccessAt: &manualAt}}
	repo := &memoryRepo{state: initial}
	school := &fakeSchool{rules: []domain.RuleWindow{{ID: "overnight", Start: "23:30", End: "01:00"}}, canCheckin: true}
	service, err := NewService(context.Background(), repo, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	service.runScheduledCheckin(context.Background(), now)
	if school.checkins != 0 {
		t.Fatalf("duplicate automatic check-in after manual success: %d", school.checkins)
	}
}
