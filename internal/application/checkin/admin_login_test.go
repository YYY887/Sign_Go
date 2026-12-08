package checkin

import (
	"context"
	"testing"
	"time"

	domain "signweb/internal/domain/checkin"
)

type loginMailProbe struct{ started chan context.Context }

func (n *loginMailProbe) Send(ctx context.Context, _ domain.SMTPSettings, _ domain.Event) (*domain.MailContent, error) {
	n.started <- ctx
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestLoginNotificationOutlivesRequestAndStopsBeforeServiceClose(t *testing.T) {
	state := domain.DefaultState()
	state.Settings.SMTP.Enabled = true
	state.Settings.SMTP.To = "fixture@example.test"
	notifier := &loginMailProbe{started: make(chan context.Context, 1)}
	service, err := NewService(context.Background(), &memoryRepo{state: state}, &fakeSchool{}, notifier, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	request, requestDone := context.WithCancel(context.Background())
	if err := service.RecordAdminLogin(request, "127.0.0.1", "desktop-fixture"); err != nil {
		t.Fatal(err)
	}
	requestDone()
	var delivery context.Context
	select {
	case delivery = <-notifier.started:
	case <-time.After(time.Second):
		t.Fatal("login notification did not start")
	}
	if delivery.Err() != nil {
		t.Fatal("completing the login request cancelled the notification")
	}
	service.Close()
	if delivery.Err() == nil {
		t.Fatal("service close did not cancel notification I/O")
	}
	if len(service.Snapshot().MailHistory) != 1 {
		t.Fatal("service returned before notification history was persisted")
	}
}
