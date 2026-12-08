package checkin

import (
	"slices"
	"strings"

	domain "signweb/internal/domain/checkin"
)

func (s *Service) addMailRecord(next *domain.State, account domain.Account, event domain.Event, recipient, status, message string, content *domain.MailContent) domain.MailRecord {
	mailEvent := s.addEvent(next, account, "邮件提醒", status == "sent", message)
	record := domain.MailRecord{ID: mailEvent.ID, At: mailEvent.At, AccountName: account.Name, Recipient: recipient, Action: event.Action, Status: status, Message: mailEvent.Message}
	if status == "sent" {
		record.Content = content
	}
	next.MailHistory = append([]domain.MailRecord{record}, next.MailHistory...)
	if len(next.MailHistory) > 200 {
		next.MailHistory = next.MailHistory[:200]
	}
	return record
}

// MailRecord returns one delivery and its archived content, if available.
func (s *Service) MailRecord(recordID string) (domain.MailRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, record := range s.state.MailHistory {
		if record.ID == recordID {
			return record, true
		}
	}
	return domain.MailRecord{}, false
}

// SearchMailHistory filters delivery summaries before the caller selects a page.
func (s *Service) SearchMailHistory(query string) []domain.MailRecord {
	records := s.MailHistory()
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return records
	}
	return slices.DeleteFunc(records, func(record domain.MailRecord) bool {
		for _, text := range []string{record.AccountName, record.Recipient, record.Action, record.Message} {
			if strings.Contains(strings.ToLower(text), query) {
				return false
			}
		}
		return true
	})
}
