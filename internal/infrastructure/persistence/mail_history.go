package persistence

import (
	"context"
	"database/sql"
	"fmt"

	"signweb/internal/domain/checkin"
)

// saveMailHistory reconciles immutable deliveries without rewriting archived bodies.
func (s *Store) saveMailHistory(ctx context.Context, tx *sql.Tx, records []checkin.MailRecord) error {
	pending := make(map[string]bool, len(records))
	for _, record := range records {
		if pending[record.ID] {
			return fmt.Errorf("duplicate mail history ID %q", record.ID)
		}
		pending[record.ID] = true
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM mail_history`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var expired []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if pending[id] {
			delete(pending, id)
		} else {
			expired = append(expired, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range expired {
		if _, err := tx.ExecContext(ctx, `DELETE FROM mail_history WHERE id=?`, id); err != nil {
			return err
		}
	}
	for i := len(records) - 1; i >= 0; i-- {
		record := records[i]
		if !pending[record.ID] {
			continue
		}
		encoded, err := s.seal(record)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO mail_history(id,payload) VALUES(?,?)`, record.ID, encoded); err != nil {
			return err
		}
	}
	return nil
}
