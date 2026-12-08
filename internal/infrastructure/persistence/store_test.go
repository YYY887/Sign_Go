package persistence

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"signweb/internal/domain/checkin"
)

func TestStoreEncryptsCredentialsAndPreservesSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	key := bytes.Repeat([]byte{42}, 32)
	initial := checkin.DefaultState().Settings
	initial.RenewTime = "07:30"
	store, err := NewStore(path, key, initial)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	state, err := store.Load(ctx)
	if err != nil || state.Settings.RenewTime != "07:30" {
		t.Fatalf("initial state: %+v %v", state, err)
	}
	state.Accounts = append(state.Accounts, checkin.Account{ID: "one", Name: "账号", Token: "private-test-token", TokenHistory: []checkin.TokenRecord{{Token: "private-old-token", Action: "已有 Token"}, {Token: "private-test-token", Action: "手动续期"}}})
	state.Settings.RenewTime = "09:15"
	state.Settings.SMTP.Password = "private-smtp-password"
	archive := checkin.MailContent{Subject: "续期通知", Text: "private-message-body", HTML: "<p>private-message-body</p>"}
	state.MailHistory = append(state.MailHistory, checkin.MailRecord{ID: "mail-one", Recipient: "private-recipient@example.com", Action: "手动续期", Status: "sent", Message: "已发送", Content: &archive})
	state.Events = append(state.Events, checkin.Event{ID: "legacy-mail", AccountName: "账号", Action: "邮件提醒", Message: "手动续期邮件发送失败：SMTP TLS 握手失败"})
	if err := store.Save(ctx, state); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("private-test-token")) || bytes.Contains(raw, []byte("private-old-token")) || bytes.Contains(raw, []byte("private-smtp-password")) || bytes.Contains(raw, []byte("private-recipient@example.com")) || bytes.Contains(raw, []byte(archive.Text)) {
		t.Fatal("plaintext credentials found in database")
	}
	reopened, err := NewStore(path, key, checkin.DefaultState().Settings)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	loaded, err := reopened.Load(ctx)
	if err != nil || len(loaded.Accounts) != 1 || loaded.Accounts[0].Token != "private-test-token" || len(loaded.Accounts[0].TokenHistory) != 2 || loaded.Accounts[0].TokenHistory[0].Token != "private-old-token" || loaded.Settings.RenewTime != "09:15" || len(loaded.MailHistory) != 2 {
		t.Fatalf("reopened state: %+v %v", loaded, err)
	}
	var legacy *checkin.MailRecord
	var delivered *checkin.MailRecord
	for i := range loaded.MailHistory {
		if loaded.MailHistory[i].ID == "legacy-mail" {
			legacy = &loaded.MailHistory[i]
		}
		if loaded.MailHistory[i].ID == "mail-one" {
			delivered = &loaded.MailHistory[i]
		}
	}
	if legacy == nil || legacy.Action != "手动续期" || legacy.Status != "failed" || legacy.Content != nil {
		t.Fatalf("legacy mail outcome missing: %+v", loaded.MailHistory)
	}
	if delivered == nil || delivered.Content == nil || *delivered.Content != archive {
		t.Fatal("sent mail archive was not restored from SQLite")
	}
}
