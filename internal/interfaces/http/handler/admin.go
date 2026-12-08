package handler

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	auth "signweb/internal/domain/auth"
)

func (h *Handler) validPassword(password string) bool {
	_, storedHash := h.service.AdminCredentials()
	if storedHash != "" {
		return auth.VerifyPassword(password, storedHash)
	}
	supplied := sha256.Sum256([]byte(password))
	return subtle.ConstantTimeCompare(supplied[:], h.passwordHash[:]) == 1
}

func (h *Handler) validAdminCredentials(email, password string) bool {
	configuredEmail, _ := h.service.AdminCredentials()
	emailMatches := configuredEmail == "" || strings.EqualFold(strings.TrimSpace(email), configuredEmail)
	passwordMatches := h.validPassword(password)
	return emailMatches && passwordMatches
}

func (h *Handler) updateAdmin(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email           string `json:"email"`
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if decode(r, &input) != nil {
		fail(w, http.StatusBadRequest, "管理员设置无效")
		return
	}
	if !h.validPassword(input.CurrentPassword) {
		fail(w, http.StatusForbidden, "当前密码错误")
		return
	}
	if err := h.service.UpdateAdmin(input.Email, input.NewPassword); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	write(w, http.StatusOK, map[string]bool{"ok": true})
}
