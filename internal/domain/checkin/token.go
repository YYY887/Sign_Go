package checkin

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
)

// NormalizeToken accepts a raw token with an optional Bearer prefix.
func NormalizeToken(raw string) (string, error) {
	token := strings.TrimSpace(raw)
	parts := strings.Fields(token)
	if len(parts) > 0 && strings.EqualFold(parts[0], "Bearer") {
		if len(parts) != 2 {
			return "", errors.New("无效 Token")
		}
		token = parts[1]
	}
	if token == "" {
		return "", errors.New("Token 不能为空")
	}
	for _, r := range token {
		if r > 127 || unicode.IsSpace(r) || r < 32 || r == 127 {
			return "", errors.New("无效 Token")
		}
	}
	return token, nil
}

// TokenExpiry returns the expiry time when the token has a readable JWT exp claim.
func TokenExpiry(token string) *time.Time {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims struct {
		Exp json.Number `json:"exp"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil
	}
	seconds, err := claims.Exp.Int64()
	if err != nil {
		return nil
	}
	expiry := time.Unix(seconds, 0)
	return &expiry
}
