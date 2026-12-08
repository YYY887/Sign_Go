package checkin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	domain "signweb/internal/domain/checkin"
)

type capturedMail struct {
	recipient string
	event     domain.Event
}

type mailCapture struct {
	results chan capturedMail
	err     error
}

func (m mailCapture) Send(_ context.Context, settings domain.SMTPSettings, event domain.Event) (*domain.MailContent, error) {
	m.results <- capturedMail{recipient: settings.To, event: event}
	if m.err != nil {
		return nil, m.err
	}
	return &domain.MailContent{From: settings.From, Subject: event.Action, Text: event.Message}, nil
}

func TestManualRenewalSendsMailAndKeepsIndependentHistory(t *testing.T) {
	state := domain.DefaultState()
	state.Settings.SMTP.Enabled = true
	state.Settings.SMTP.To = "default@example.com"
	state.Accounts = []domain.Account{{ID: "one", Name: "账号", Token: "old-token", EmailTo: "account@example.com", Enabled: true}}
	mail := &fakeNotifier{}
	service, err := NewService(context.Background(), &memoryRepo{state: state}, &fakeSchool{token: "new-token"}, mail, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	event, err := service.Renew(context.Background(), "one", false)
	if err != nil || !event.Success || len(mail.events) != 1 || mail.events[0].Action != "手动续期" || mail.recipients[0] != "account@example.com" {
		t.Fatalf("manual renewal notification: event=%+v err=%v mail=%+v", event, err, mail.events)
	}
	history := service.Snapshot().MailHistory
	if len(history) != 1 || history[0].Status != "sent" || history[0].Action != "手动续期" || history[0].Recipient != "account@example.com" {
		t.Fatalf("mail history: %+v", history)
	}
	if history[0].Content == nil || history[0].Content.Text != event.Message {
		t.Fatal("archived body does not match what the sender received")
	}
}

func TestAccountOperationsSkipUnconfiguredMailSilently(t *testing.T) {
	for _, test := range []struct {
		name    string
		enabled bool
		to      string
	}{
		{name: "SMTP disabled", to: "default@example.com"},
		{name: "missing recipient", enabled: true, to: "  "},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			state := domain.DefaultState()
			state.Settings.SMTP.Enabled, state.Settings.SMTP.To = test.enabled, test.to
			state.Accounts = []domain.Account{{ID: "one", Name: "账号", Token: "old-token", Enabled: true}}
			mail := &fakeNotifier{}
			service, err := NewService(ctx, &memoryRepo{state: state}, &fakeSchool{token: "new-token"}, mail, testLogger(), false, 3)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.CheckIn(ctx, "one", true); err != nil {
				t.Fatal(err)
			}
			if _, err := service.Renew(ctx, "one", false); err != nil {
				t.Fatal(err)
			}
			if mail.sent != 0 || len(service.MailHistory()) != 0 {
				t.Fatal("an unconfigured notification was sent or recorded")
			}
			events := service.Events()
			if len(events) != 2 || events[0].Action != "手动续期" || events[1].Action != "自动签到" {
				t.Fatalf("expected only the two account operations: %+v", events)
			}
		})
	}
}

func TestMissingRecipientSkipsAdminAndExpiryMail(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 22, 0, 0, 0, china())
	state := domain.DefaultState()
	state.Settings.SMTP.Enabled = true
	state.Accounts = []domain.Account{{ID: "one", Name: "账号", Token: jwt(now.Add(time.Hour)), Enabled: true}}
	mail := mailCapture{results: make(chan capturedMail, 4)}
	service, err := NewService(ctx, &memoryRepo{state: state}, &fakeSchool{}, mail, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	if err := service.RecordAdminLogin(ctx, "203.0.113.9", "Browser"); err != nil {
		t.Fatal(err)
	}
	if err := service.noticeExpiry(ctx, "one", now); err != nil {
		t.Fatal(err)
	}
	select {
	case sent := <-mail.results:
		t.Fatalf("unexpected send with no recipient: %s", sent.event.Action)
	default:
	}
	events := service.Events()
	if len(events) != 1 || events[0].Action != "管理员登录" || len(service.MailHistory()) != 0 || service.Accounts()[0].LastExpiryNoticeDate != "" {
		t.Fatalf("unconfigured mail added an event or consumed the expiry reminder: %+v", events)
	}

	settings := domain.SMTPSettings{Enabled: true, Host: "smtp.example.com", Port: 465, TLSMode: "tls", From: "sender@example.com", To: "default@example.com"}
	if err := service.UpdateMailSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := service.noticeExpiry(ctx, "one", now); err != nil {
		t.Fatal(err)
	}
	select {
	case sent := <-mail.results:
		if sent.recipient != settings.To || sent.event.Action != "Token 临期" {
			t.Fatalf("expected the configured expiry mail: %+v", sent)
		}
	default:
		t.Fatal("expected the expiry reminder once a recipient was configured")
	}
}

func TestAdminLoginMailUsesAdminEmailAndSanitizesUserAgent(t *testing.T) {
	state := domain.DefaultState()
	state.Settings.SMTP.Enabled = true
	state.Settings.SMTP.To = "default@example.com"
	state.Settings.AdminEmail = "admin@example.com"
	mail := mailCapture{results: make(chan capturedMail, 1)}
	service, err := NewService(context.Background(), &memoryRepo{state: state}, &fakeSchool{}, mail, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RecordAdminLogin(context.Background(), "203.0.113.9", "Browser/1.0\r\nInjected: value"); err != nil {
		t.Fatal(err)
	}
	select {
	case sent := <-mail.results:
		if sent.recipient != "admin@example.com" || sent.event.Action != "管理员登录" || !strings.Contains(sent.event.Message, "203.0.113.9") || strings.Contains(sent.event.Message, "\r") || strings.Contains(sent.event.Message, "\nInjected") {
			t.Fatalf("admin login mail: %+v", sent)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("admin login mail was not sent")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		history := service.Snapshot().MailHistory
		if len(history) == 1 {
			if history[0].Status != "sent" || history[0].Recipient != "admin@example.com" {
				t.Fatalf("admin mail history: %+v", history)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("admin mail result was not persisted")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSendTestMailRecordsFailureAndRecipient(t *testing.T) {
	state := domain.DefaultState()
	state.Settings.SMTP = domain.SMTPSettings{Enabled: true, Host: "smtp.example.com", Port: 465, TLSMode: "tls", From: "sender@example.com", To: "default@example.com"}
	mail := mailCapture{results: make(chan capturedMail, 1), err: errors.New("SMTP unavailable")}
	service, err := NewService(context.Background(), &memoryRepo{state: state}, &fakeSchool{}, mail, testLogger(), false, 3)
	if err != nil {
		t.Fatal(err)
	}
	record, err := service.SendTestMail(context.Background(), "other@example.com")
	if err != nil || record.Status != "failed" || record.Recipient != "other@example.com" || !strings.Contains(record.Message, "SMTP unavailable") {
		t.Fatalf("test mail result: %+v %v", record, err)
	}
	if sent := <-mail.results; sent.event.Action != "测试邮件" || sent.recipient != "other@example.com" {
		t.Fatalf("test mail send: %+v", sent)
	}
	if len(service.Snapshot().MailHistory) != 1 {
		t.Fatal("test mail was not recorded")
	}
}
