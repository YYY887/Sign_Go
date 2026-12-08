package handler

import (
	"net/http"

	domain "signweb/internal/domain/checkin"
)

type mailSummary struct {
	domain.MailRecord
	HasContent bool `json:"hasContent"`
}

func summarizeMail(record domain.MailRecord) mailSummary {
	hasContent := record.Content != nil
	record.Content = nil
	return mailSummary{MailRecord: record, HasContent: hasContent}
}

func (h *Handler) mailHistory(w http.ResponseWriter, r *http.Request) {
	request, ok := readPage(w, r)
	if !ok {
		return
	}
	records, page := takePage(h.service.SearchMailHistory(r.URL.Query().Get("q")), request)
	summaries := make([]mailSummary, 0, len(records))
	for _, record := range records {
		summaries = append(summaries, summarizeMail(record))
	}
	writeList(w, summaries, page)
}

func (h *Handler) mailHistoryDetail(w http.ResponseWriter, r *http.Request) {
	record, ok := h.service.MailRecord(r.PathValue("id"))
	if !ok {
		fail(w, http.StatusNotFound, "邮件记录不存在")
		return
	}
	write(w, http.StatusOK, record)
}
