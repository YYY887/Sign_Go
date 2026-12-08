// Package auth contains administrator credential rules independent of HTTP and storage.
package auth

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

const passwordIterations = 210000

// HashPassword derives a salted administrator password hash.
func HashPassword(password string, salt []byte) (string, error) {
	derived, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(derived), nil
}

// VerifyPassword checks a stored salted hash without exposing its derived key.
func VerifyPassword(password, encoded string) bool {
	saltHex, keyHex, ok := strings.Cut(encoded, ":")
	if !ok || len(saltHex) != 32 || len(keyHex) != 64 {
		return false
	}
	salt, saltErr := hex.DecodeString(saltHex)
	want, keyErr := hex.DecodeString(keyHex)
	if saltErr != nil || keyErr != nil {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	return err == nil && subtle.ConstantTimeCompare(actual, want) == 1
}
