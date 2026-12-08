package handler

import (
	"net/http"
	"strconv"
	"time"

	domain "signweb/internal/domain/checkin"
)

func accountViews(accounts []domain.Account, now time.Time) []accountView {
	result := make([]accountView, 0, len(accounts))
	for _, item := range accounts {
		var suffix string
		if len(item.Token) > 6 {
			suffix = item.Token[len(item.Token)-6:]
		}
		period := item.CheckinPeriod.At(now)
		result = append(result, accountView{
			ID: item.ID, Name: item.Name, Nickname: item.Nickname, Number: item.Number,
			UserClass: item.UserClass, AvatarURL: item.AvatarURL, Rules: item.Rules, ProfileCheckedAt: item.ProfileCheckedAt,
			EmailTo: item.EmailTo, Enabled: item.Enabled, CheckinPeriod: period,
			AutoRenew: item.AutoRenew, RenewBeforeDays: item.RenewBeforeDays, TokenSuffix: suffix,
			ExpiresAt: domain.TokenExpiry(item.Token), LastResult: item.LastResult, LastSuccessAt: item.LastSuccessAt,
		})
	}
	return result
}

func (h *Handler) accounts(w http.ResponseWriter, r *http.Request) {
	request, ok := readPage(w, r)
	if !ok {
		return
	}
	accounts := h.service.Accounts()
	now := time.Now()
	enabledCount, batchCheckinAvailableCount := 0, 0
	for _, account := range accounts {
		if account.Enabled {
			enabledCount++
		}
		if account.BatchCheckinAvailable(now) {
			batchCheckinAvailableCount++
		}
	}
	items, page := takePage(accounts, request)
	auto, days := h.service.Defaults()
	write(w, http.StatusOK, map[string]any{
		"accounts": accountViews(items, now), "enabledCount": enabledCount, "batchCheckinAvailableCount": batchCheckinAvailableCount,
		"page": page.Page, "pageSize": page.PageSize, "total": page.Total,
		"defaults": map[string]any{"autoRenew": auto, "renewBeforeDays": days},
	})
}

func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	request, ok := readPage(w, r)
	if !ok {
		return
	}
	items, page := takePage(h.service.Events(), request)
	writeList(w, items, page)
}

func (h *Handler) readAdmin(w http.ResponseWriter, _ *http.Request) {
	email, _ := h.service.AdminCredentials()
	write(w, http.StatusOK, map[string]string{"email": email})
}

func (h *Handler) readAutomation(w http.ResponseWriter, _ *http.Request) {
	settings := h.service.Settings()
	write(w, http.StatusOK, map[string]any{"autoCheckin": settings.AutoCheckin, "checkinTime": settings.CheckinTime, "renewTime": settings.RenewTime})
}

func (h *Handler) updateAutomation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		AutoCheckin bool   `json:"autoCheckin"`
		CheckinTime string `json:"checkinTime"`
		RenewTime   string `json:"renewTime"`
	}
	if decode(r, &input) != nil {
		fail(w, http.StatusBadRequest, "自动任务设置无效")
		return
	}
	if err := h.service.UpdateAutomation(input.AutoCheckin, input.CheckinTime, input.RenewTime); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	write(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) readMailSettings(w http.ResponseWriter, _ *http.Request) {
	settings := h.service.Settings()
	hasPassword := settings.SMTP.Password != ""
	settings.SMTP.Password = ""
	write(w, http.StatusOK, map[string]any{"smtp": settings.SMTP, "smtpPasswordSet": hasPassword, "adminEmail": settings.AdminEmail})
}

func (h *Handler) updateMailSettings(w http.ResponseWriter, r *http.Request) {
	var input domain.SMTPSettings
	if decode(r, &input) != nil {
		fail(w, http.StatusBadRequest, "邮件配置无效")
		return
	}
	if err := h.service.UpdateMailSettings(input); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	write(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	accountLimit, activityLimit := 5, 5
	if value := query.Get("accountLimit"); value != "" {
		var err error
		accountLimit, err = strconv.Atoi(value)
		if err != nil || accountLimit < 1 || accountLimit > 100 {
			fail(w, http.StatusBadRequest, "账号预览数量必须在 1 到 100 之间")
			return
		}
	}
	if value := query.Get("activityLimit"); value != "" {
		var err error
		activityLimit, err = strconv.Atoi(value)
		if err != nil || activityLimit < 1 || activityLimit > 200 {
			fail(w, http.StatusBadRequest, "活动数量必须在 1 到 200 之间")
			return
		}
	}
	result := h.service.Overview(accountLimit, activityLimit)
	write(w, http.StatusOK, map[string]any{
		"accountCount": result.AccountCount, "enabledCount": result.EnabledCount, "batchCheckinAvailableCount": result.BatchCheckinAvailableCount,
		"signedToday": result.SignedToday, "expiringCount": result.ExpiringCount,
		"accounts": accountViews(result.Accounts, result.AsOf), "events": result.Events,
		"autoCheckin": result.AutoCheckin, "checkinTime": result.CheckinTime,
	})
}
