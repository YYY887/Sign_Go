// Package persistence stores encrypted credentials and operational state in SQLite.
package persistence

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"signweb/internal/domain/checkin"

	_ "modernc.org/sqlite"
)

// Store owns the local SQLite connection and encrypts account and SMTP values.
type Store struct {
	db  *sql.DB
	key []byte
}

// NewStore opens SQLite and initializes settings only when creating a new database.
func NewStore(path string, key []byte, initial checkin.Settings) (*Store, error) {
	if path == "" || len(key) != 32 {
		return nil, errors.New("invalid database path or encryption key")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db, key: append([]byte(nil), key...)}
	if _, err = db.Exec(`PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON;
        CREATE TABLE IF NOT EXISTS accounts (id TEXT PRIMARY KEY, payload BLOB NOT NULL);
        CREATE TABLE IF NOT EXISTS settings (id INTEGER PRIMARY KEY CHECK(id=1), payload BLOB NOT NULL);
        CREATE TABLE IF NOT EXISTS events (id TEXT PRIMARY KEY, payload TEXT NOT NULL);
        CREATE TABLE IF NOT EXISTS mail_history (id TEXT PRIMARY KEY, payload BLOB NOT NULL);`); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize database: %w", err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		db.Close()
		return nil, fmt.Errorf("set database permissions: %w", err)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM settings`).Scan(&count); err != nil {
		db.Close()
		return nil, err
	}
	if count == 0 {
		encoded, err := store.seal(initial)
		if err != nil {
			db.Close()
			return nil, err
		}
		if _, err = db.Exec(`INSERT INTO settings(id,payload) VALUES(1,?)`, encoded); err != nil {
			db.Close()
			return nil, err
		}
	}
	return store, nil
}

// Close closes the database connection.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) seal(value any) ([]byte, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plain, nil)...), nil
}

func (s *Store) open(raw []byte, value any) error {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	if len(raw) < gcm.NonceSize() {
		return errors.New("encrypted database value is truncated")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return fmt.Errorf("decrypt database value: %w", err)
	}
	return json.Unmarshal(plain, value)
}

// Load returns the current persisted state.
func (s *Store) Load(ctx context.Context) (checkin.State, error) {
	state := checkin.DefaultState()
	var settingsRaw []byte
	if err := s.db.QueryRowContext(ctx, `SELECT payload FROM settings WHERE id=1`).Scan(&settingsRaw); err != nil {
		return state, err
	}
	if err := s.open(settingsRaw, &state.Settings); err != nil {
		return state, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT payload FROM accounts ORDER BY id`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return state, err
		}
		var account checkin.Account
		if err := s.open(raw, &account); err != nil {
			return state, err
		}
		state.Accounts = append(state.Accounts, account)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	if err := rows.Close(); err != nil {
		return state, err
	}
	eventRows, err := s.db.QueryContext(ctx, `SELECT payload FROM events ORDER BY rowid DESC LIMIT 200`)
	if err != nil {
		return state, err
	}
	for eventRows.Next() {
		var raw string
		if err := eventRows.Scan(&raw); err != nil {
			return state, err
		}
		var event checkin.Event
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			return state, err
		}
		state.Events = append(state.Events, event)
	}
	if err := eventRows.Err(); err != nil {
		eventRows.Close()
		return state, err
	}
	if err := eventRows.Close(); err != nil {
		return state, err
	}
	mailRows, err := s.db.QueryContext(ctx, `SELECT payload FROM mail_history ORDER BY rowid DESC LIMIT 200`)
	if err != nil {
		return state, err
	}
	for mailRows.Next() {
		var raw []byte
		if err := mailRows.Scan(&raw); err != nil {
			return state, err
		}
		var record checkin.MailRecord
		if err := s.open(raw, &record); err != nil {
			return state, err
		}
		state.MailHistory = append(state.MailHistory, record)
	}
	if err := mailRows.Err(); err != nil {
		mailRows.Close()
		return state, err
	}
	if err := mailRows.Close(); err != nil {
		return state, err
	}
	known := make(map[string]bool, len(state.MailHistory))
	for _, record := range state.MailHistory {
		known[record.ID] = true
	}
	// Older versions only wrote mail outcomes to the shared execution log.
	for _, event := range state.Events {
		if event.Action != "邮件提醒" || known[event.ID] {
			continue
		}
		action, _, found := strings.Cut(event.Message, "邮件")
		if !found || action == "" {
			action = "历史通知"
		}
		status := "failed"
		if event.Success {
			status = "sent"
		}
		state.MailHistory = append(state.MailHistory, checkin.MailRecord{ID: event.ID, At: event.At, AccountName: event.AccountName, Action: action, Status: status, Message: event.Message})
	}
	slices.SortFunc(state.MailHistory, func(a, b checkin.MailRecord) int { return b.At.Compare(a.At) })
	if len(state.MailHistory) > 200 {
		state.MailHistory = state.MailHistory[:200]
	}
	return state, nil
}

// Save atomically replaces accounts, settings, and bounded event history.
func (s *Store) Save(ctx context.Context, state checkin.State) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	encoded, err := s.seal(state.Settings)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE settings SET payload=? WHERE id=1`, encoded); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM accounts`); err != nil {
		return err
	}
	for _, account := range state.Accounts {
		encoded, err := s.seal(account)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts(id,payload) VALUES(?,?)`, account.ID, encoded); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM events`); err != nil {
		return err
	}
	for i := len(state.Events) - 1; i >= 0; i-- {
		event := state.Events[i]
		raw, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO events(id,payload) VALUES(?,?)`, event.ID, string(raw)); err != nil {
			return err
		}
	}
	if err := s.saveMailHistory(ctx, tx, state.MailHistory); err != nil {
		return err
	}
	return tx.Commit()
}
