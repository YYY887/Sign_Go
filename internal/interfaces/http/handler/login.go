package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"signweb/internal/application/auth"
)

type loginChallengeView struct {
	PublicKey string `json:"publicKey"`
	Challenge string `json:"challenge"`
}

type loginEnvelope struct {
	Challenge  string `json:"challenge"`
	WrappedKey []byte `json:"wrappedKey"`
	IV         []byte `json:"iv"`
	Ciphertext []byte `json:"ciphertext"`
}

func (h *Handler) loginChallenge(w http.ResponseWriter, _ *http.Request) {
	publicKey, challenge, err := h.loginCrypto.Issue()
	if err != nil {
		h.logger.Error("生成登录挑战失败", "error", err)
		fail(w, http.StatusInternalServerError, "暂时无法准备登录，请重试")
		return
	}
	write(w, http.StatusOK, loginChallengeView{PublicKey: publicKey, Challenge: challenge})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var envelope loginEnvelope
	// The encoded envelope includes a Base64 representation of the encrypted input.
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 48<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&envelope) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		fail(w, http.StatusBadRequest, "请刷新页面后重新提交加密登录请求")
		return
	}
	plaintext, err := h.loginCrypto.Open(envelope.Challenge, envelope.WrappedKey, envelope.IV, envelope.Ciphertext)
	if errors.Is(err, auth.ErrLoginBusy) {
		fail(w, http.StatusServiceUnavailable, "登录请求过多，请稍后重试")
		return
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "登录请求无效或已过期，请重新登录")
		return
	}
	defer clear(plaintext)
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if json.Unmarshal(plaintext, &input) != nil {
		fail(w, http.StatusBadRequest, "登录请求格式无效")
		return
	}
	if !h.validAdminCredentials(input.Email, input.Password) {
		fail(w, http.StatusUnauthorized, "邮箱或密码错误")
		return
	}
	token, expiry, err := h.issueJWT()
	if err != nil {
		fail(w, http.StatusInternalServerError, "登录失败")
		return
	}
	if err := h.service.RecordAdminLogin(r.Context(), clientIP(r), r.UserAgent()); err != nil {
		h.logger.Error("管理员登录记录失败", "error", err)
	}
	write(w, http.StatusOK, map[string]any{"session": token, "expiresAt": expiry})
}
