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
