package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

const sessionLifetime = 30 * 24 * time.Hour

var jwtHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

type adminClaims struct {
	Issuer  string `json:"iss"`
	Subject string `json:"sub"`
	Issued  int64  `json:"iat"`
	Expiry  int64  `json:"exp"`
	Version string `json:"ver"`
}

func (h *Handler) issueJWT() (string, time.Time, error) {
	now := time.Now()
	expiry := now.Add(sessionLifetime)
	claims := adminClaims{Issuer: "signweb", Subject: "admin", Issued: now.Unix(), Expiry: expiry.Unix(), Version: h.service.AdminSessionVersion()}
	encoded, err := json.Marshal(claims)
	if err != nil {
		return "", time.Time{}, err
	}
	message := jwtHeader + "." + base64.RawURLEncoding.EncodeToString(encoded)
	mac := hmac.New(sha256.New, h.sessionKey)
	_, _ = mac.Write([]byte(message))
	return message + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), expiry, nil
}

func (h *Handler) verifyJWT(token string) bool {
	if len(token) > 4096 {
		return false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != jwtHeader {
		return false
	}
	signature, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil || len(signature) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, h.sessionKey)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var claims adminClaims
	if json.Unmarshal(raw, &claims) != nil {
		return false
	}
	now := time.Now().Unix()
	return claims.Issuer == "signweb" && claims.Subject == "admin" && claims.Issued <= now+60 && claims.Expiry > now && claims.Expiry-claims.Issued <= int64(sessionLifetime.Seconds()) && claims.Version == h.service.AdminSessionVersion()
}
