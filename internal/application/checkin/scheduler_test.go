package checkin

import (
	"context"
	"testing"
	"time"

	domain "signweb/internal/domain/checkin"
)

type waitingProfileSchool struct {
	fakeSchool
	started chan struct{}
}

func (s *waitingProfileSchool) Profile(ctx context.Context, _ string) (domain.Profile, error) {
	close(s.started)
	<-ctx.Done()
	return domain.Profile{}, ctx.Err()
}

func TestBackgroundShutdownWaitsForCancelledIO(t *testing.T) {
	initial := domain.DefaultState()
	initial.Accounts = []domain.Account{{ID: "fixture", Enabled: true, Token: "fixture"}}
	school := &waitingProfileSchool{started: make(chan struct{})}
	service, err := NewService(context.Background(), &memoryRepo{state: initial}, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.RunBackground(ctx)
	}()
	select {
	case <-school.started:
	case <-time.After(2 * time.Second):
		t.Fatal("background maintenance did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("background shutdown failed to stop its I/O and timer workers")
	}
}

func TestAlreadyCancelledBackgroundDoesNotStartOperations(t *testing.T) {
	initial := domain.DefaultState()
	initial.Accounts = []domain.Account{{ID: "fixture", Enabled: true, AutoRenew: true, Token: jwt(time.Now().Add(-time.Hour))}}
	school := &fakeSchool{}
	service, err := NewService(context.Background(), &memoryRepo{state: initial}, school, &fakeNotifier{}, testLogger(), true, 3)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service.RunBackground(ctx)
	if school.checkins != 0 || school.renews != 0 || school.profiles != 0 {
		t.Fatal("cancelled application started an operation")
	}
}

type notifyCheckinSchool struct {
	fakeSchool
	submitted chan struct{}
}

func (s *notifyCheckinSchool) CheckIn(ctx context.Context, token, ruleID string) (string, error) {
	message, err := s.fakeSchool.CheckIn(ctx, token, ruleID)
	close(s.submitted)
	return message, err
}

func TestScheduleRunsWhenAppStartsAfterConfiguredTime(t *testing.T) {
	state := domain.DefaultState()
	state.Settings.AutoCheckin = true
	state.Accounts = []domain.Account{{ID: "one", Enabled: true, Token: "fixture"}}
	repo := &memoryRepo{state: state}
	school := &notifyCheckinSchool{
		fakeSchool: fakeSchool{
			rules:      []domain.RuleWindow{{ID: "late", Start: "22:00", End: "22:30"}},
			canCheckin: true,
		},
		submitted: make(chan struct{}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	service, err := NewService(ctx, repo, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	service.now = func() time.Time { return time.Date(2026, 12, 18, 22, 3, 41, 0, china()) }
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		service.runCheckinSchedule(ctx)
	}()
	select {
	case <-school.submitted:
		cancel()
	case <-ctx.Done():
		t.Error("startup missed the still-open check-in window")
	}
	<-finished
	if school.checkins != 1 || repo.state.Accounts[0].LastCheckinDate != "2026-12-18" {
		t.Fatalf("startup submission not saved: submissions=%d, date=%q", school.checkins, repo.state.Accounts[0].LastCheckinDate)
	}
}

func TestDelayedCheckInStaysInOriginalRuleWindow(t *testing.T) {
	for _, tc := range []struct {
		name         string
		start, end   string
		delay        time.Duration
		allow        bool
		wantCheckins int
	}{
		{name: "before close", start: "22:00", end: "22:30", delay: 3 * time.Minute, allow: true, wantCheckins: 1},
		{name: "after close", start: "22:00", end: "22:30", delay: 31 * time.Minute, allow: true},
		{name: "configured outside rule", start: "22:30", end: "23:00", delay: 40 * time.Minute, allow: true},
		{name: "next day's rule", start: "22:00", end: "22:30", delay: 24*time.Hour + 3*time.Minute, allow: true},
		{name: "same window after midnight", start: "22:00", end: "01:00", delay: 2*time.Hour + 3*time.Minute, allow: true, wantCheckins: 1},
		{name: "school disallows", start: "22:00", end: "22:30", delay: 3 * time.Minute, allow: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheduled := time.Date(2026, 12, 18, 22, 0, 0, 0, china())
			state := domain.DefaultState()
			state.Settings.AutoCheckin = true
			state.Accounts = []domain.Account{{ID: "one", Enabled: true, Token: "fixture"}}
			school := &fakeSchool{
				rules:      []domain.RuleWindow{{ID: "late", Start: tc.start, End: tc.end}},
				canCheckin: tc.allow,
			}
			service, err := NewService(context.Background(), &memoryRepo{state: state}, school, &fakeNotifier{}, testLogger(), false, 3)
			if err != nil {
				t.Fatal(err)
			}
			defer service.Close()
			service.now = func() time.Time { return scheduled.Add(tc.delay) }
			service.runScheduledCheckin(context.Background(), scheduled)
			service.runScheduledCheckin(context.Background(), scheduled)
			if school.checkins != tc.wantCheckins {
				t.Fatalf("submissions=%d, want %d", school.checkins, tc.wantCheckins)
			}
		})
	}
}

type delayedStatusSchool struct {
	fakeSchool
	advanceClock func()
}

func (s *delayedStatusSchool) CanCheckIn(ctx context.Context, token, ruleID string) (bool, error) {
	s.advanceClock()
	return s.fakeSchool.CanCheckIn(ctx, token, ruleID)
}

func TestScheduledCheckInRevalidatesWindowAfterStatusRequest(t *testing.T) {
	scheduled := time.Date(2026, 12, 18, 22, 0, 0, 0, china())
	now := scheduled.Add(30 * time.Minute)
	state := domain.DefaultState()
	state.Settings.AutoCheckin = true
	state.Accounts = []domain.Account{{ID: "one", Enabled: true, Token: "fixture"}}
	school := &delayedStatusSchool{
		fakeSchool: fakeSchool{
			rules:      []domain.RuleWindow{{ID: "late", Start: "22:00", End: "22:30"}},
			canCheckin: true,
		},
		advanceClock: func() { now = now.Add(time.Minute) },
	}
	service, err := NewService(context.Background(), &memoryRepo{state: state}, school, &fakeNotifier{}, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	service.now = func() time.Time { return now }
	service.runScheduledCheckin(context.Background(), scheduled)
	if school.statusCalls != 1 || school.checkins != 0 {
		t.Fatalf("submitted after the rule closed: status=%d submissions=%d", school.statusCalls, school.checkins)
	}
}
