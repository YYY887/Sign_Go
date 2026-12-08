package checkin

import (
	"context"
	"testing"
	"time"

	domain "signweb/internal/domain/checkin"
)

type blockedRefresh struct {
	fakeSchool
	entered chan struct{}
	leave   chan struct{}
}

func (s *blockedRefresh) Refresh(ctx context.Context, _ string) (string, error) {
	close(s.entered)
	select {
	case <-s.leave:
		return "renewed-token", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

type blockedNotifier struct{ entered, leave chan struct{} }

func (m blockedNotifier) Send(ctx context.Context, _ domain.SMTPSettings, _ domain.Event) (*domain.MailContent, error) {
	close(m.entered)
	select {
	case <-m.leave:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestPageReadsContinueDuringSchoolAndSMTPRequests(t *testing.T) {
	state := domain.DefaultState()
	state.Settings.SMTP.Enabled = true
	state.Settings.SMTP.To = "default@example.com"
	state.Accounts = []domain.Account{{ID: "one", Name: "测试账号", Token: "old-token", Enabled: true}}
	school := &blockedRefresh{entered: make(chan struct{}), leave: make(chan struct{}, 1)}
	mail := blockedNotifier{entered: make(chan struct{}), leave: make(chan struct{}, 1)}
	t.Cleanup(func() {
		close(school.leave)
		close(mail.leave)
	})
	s, err := NewService(context.Background(), &memoryRepo{state: state}, school, mail, testLogger(), true, 3)
	if err != nil {
		t.Fatal(err)
	}

	renewed := make(chan error, 1)
	go func() {
		_, err := s.Renew(context.Background(), "one", false)
		renewed <- err
	}()

	assertRead := func(stage, wantToken string) {
		t.Helper()
		type result struct {
			token   string
			history int
		}
		finished := make(chan result, 1)
		go func() {
			finished <- result{s.Accounts()[0].Token, len(s.MailHistory())}
		}()
		select {
		case data := <-finished:
			if data.token != wantToken || data.history != 0 {
				t.Fatalf("%s returned the wrong committed state", stage)
			}
		case <-time.After(time.Second):
			t.Fatalf("page read is blocked by %s", stage)
		}
	}

	select {
	case <-school.entered:
	case <-time.After(time.Second):
		t.Fatal("refresh did not start")
	}
	assertRead("school refresh", "old-token")
	school.leave <- struct{}{}

	select {
	case <-mail.entered:
	case <-time.After(time.Second):
		t.Fatal("mail send did not start")
	}
	assertRead("SMTP send", "renewed-token")
	mail.leave <- struct{}{}

	select {
	case err := <-renewed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("renewal did not finish")
	}
	records := s.MailHistory()
	if len(records) != 1 || records[0].Status != "sent" {
		t.Fatalf("missing completed mail delivery record: %+v", records)
	}
}
