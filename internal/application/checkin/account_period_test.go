package checkin

import (
	"context"
	"testing"
	"time"

	domain "signweb/internal/domain/checkin"
)

func TestAccountPeriodOnlyRestartsOnNewDurationOrExplicitReset(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 23, 20, 0, 0, china())
	repo := &memoryRepo{state: domain.DefaultState()}
	service, err := NewService(ctx, repo, &fakeSchool{}, &fakeNotifier{}, testLogger(), true, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }

	account, err := service.UpsertAccount(ctx, "", AccountUpdate{Name: "账号", Token: "fixture-token", Enabled: true})
	if err != nil || account.CheckinPeriod.At(now).State != "permanent" {
		t.Fatalf("new account should be permanent by default: %v", err)
	}
	duration := 1
	update := AccountUpdate{Name: "账号", Enabled: true, CheckinDays: &duration}
	account, err = service.UpsertAccount(ctx, account.ID, update)
	if err != nil || !account.CheckinPeriod.StartsAt.Equal(now) {
		t.Fatalf("period should begin immediately, even after daily check-in: %v", err)
	}
	original := account.CheckinPeriod
	now = now.Add(2 * time.Hour)
	update.Name = "新名称"
	account, err = service.UpsertAccount(ctx, account.ID, update)
	if err != nil || account.CheckinPeriod != original {
		t.Fatalf("saving the same duration changed its start: %v", err)
	}
	for _, enabled := range []bool{false, true} {
		if err := service.SetAccountEnabled(ctx, account.ID, enabled); err != nil {
			t.Fatal(err)
		}
		saved := repo.state.Accounts[0]
		if saved.Enabled != enabled || saved.CheckinPeriod != original || saved.Token != "fixture-token" {
			t.Fatal("quick toggle did not preserve the account credentials and period")
		}
	}
	update.RestartCheckinPeriod = true
	account, err = service.UpsertAccount(ctx, account.ID, update)
	if err != nil || !account.CheckinPeriod.StartsAt.Equal(now) {
		t.Fatalf("explicit reset did not restart from save time: %v", err)
	}
	duration = 0
	update.RestartCheckinPeriod = false
	account, err = service.UpsertAccount(ctx, account.ID, update)
	if err != nil || account.CheckinPeriod.At(now).State != "permanent" {
		t.Fatalf("account did not return to permanent: %v", err)
	}
}

func TestExpiredAndDisabledAccountsAreSkippedExceptForSingleCheckin(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 22, 0, 0, 0, china())
	state := domain.DefaultState()
	state.Settings.AutoCheckin = true
	state.Accounts = []domain.Account{
		{ID: "permanent", Token: "fixture-permanent", Enabled: true},
		{ID: "active", Token: "fixture-active", Enabled: true, CheckinPeriod: domain.CheckinPeriod{Days: 1, StartsAt: now.Add(-time.Hour)}},
		{ID: "expired", Token: "fixture-expired", Enabled: true, CheckinPeriod: domain.CheckinPeriod{Days: 1, StartsAt: now.Add(-24 * time.Hour)}},
		{ID: "disabled", Token: "fixture-disabled", Enabled: false},
	}
	school := &fakeSchool{canCheckin: true, rules: []domain.RuleWindow{{ID: "fixture-rule", Start: "21:00", End: "23:00"}}}
	service, err := NewService(ctx, &memoryRepo{state: state}, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	service.runScheduledCheckin(ctx, now)
	if school.checkins != 2 || school.statusCalls != 2 {
		t.Fatalf("scheduled run submitted %d requests after %d status checks", school.checkins, school.statusCalls)
	}
	results := service.CheckInAll(ctx)
	if len(results) != 2 || results[0].AccountID != "permanent" || results[1].AccountID != "active" {
		t.Fatalf("batch included ineligible accounts: %+v", results)
	}
	for _, id := range []string{"expired", "disabled"} {
		event, err := service.CheckIn(ctx, id, false)
		if err != nil || !event.Success {
			t.Fatalf("manual check-in for %s was blocked: %v", id, err)
		}
	}
	if overview := service.Overview(5, 5); overview.EnabledCount != 3 || overview.BatchCheckinAvailableCount != 2 {
		t.Fatalf("overview has incorrect batch eligibility counts: %+v", overview)
	}
}

func TestAutomaticRenewalIsIndependentOfCheckinPeriodAndSwitch(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 22, 0, 0, 0, china())
	oldToken := jwt(now.Add(time.Hour))
	newToken := jwt(now.Add(30 * 24 * time.Hour))
	state := domain.DefaultState()
	state.Accounts = []domain.Account{
		{ID: "expired", Token: oldToken, Enabled: true, AutoRenew: true, RenewBeforeDays: 3,
			ProfileCheckedAt: &now, CheckinPeriod: domain.CheckinPeriod{Days: 1, StartsAt: now.Add(-48 * time.Hour)}},
		{ID: "disabled", Token: oldToken, AutoRenew: true, RenewBeforeDays: 3},
		{ID: "manual-only", Token: oldToken, RenewBeforeDays: 3},
	}
	school := &fakeSchool{token: newToken}
	service, err := NewService(ctx, &memoryRepo{state: state}, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	service.Tick(ctx)
	service.Tick(ctx)
	accounts := service.Accounts()
	if school.renews != 2 || accounts[0].Token != newToken || accounts[1].Token != newToken || accounts[2].Token != oldToken {
		t.Fatalf("renewal should only depend on its own settings: got %d refreshes", school.renews)
	}
}
