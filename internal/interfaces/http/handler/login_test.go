package handler

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"signweb/internal/application/auth"
	domain "signweb/internal/domain/checkin"
)

func newTestLoginProtector(t *testing.T) *auth.LoginProtector {
	t.Helper()
	protector, err := auth.NewLoginProtector()
	if err != nil {
		t.Fatal(err)
	}
	return protector
}

func prepareEncryptedLogin(t *testing.T, handler http.Handler, credentials string) loginEnvelope {
	t.Helper()
	response := performRequest(handler, http.MethodGet, "/api/login/challenge", "", "")
	var challenge loginChallengeView
	if err := json.Unmarshal(response.Body.Bytes(), &challenge); response.Code != http.StatusOK || err != nil || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("failed to get uncached login challenge: HTTP %d, %v", response.Code, err)
	}
	publicBytes, err := base64.StdEncoding.DecodeString(challenge.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	public, err := x509.ParsePKIXPublicKey(publicBytes)
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, public.(*rsa.PublicKey), key, nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	iv := make([]byte, aead.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		t.Fatal(err)
	}
	return loginEnvelope{Challenge: challenge.Challenge, WrappedKey: wrapped, IV: iv, Ciphertext: aead.Seal(nil, iv, []byte(credentials), []byte(challenge.Challenge))}
}

func postLoginEnvelope(t *testing.T, handler http.Handler, envelope loginEnvelope) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return performRequest(handler, http.MethodPost, "/api/login", string(payload), "")
}

func submitEncryptedLogin(t *testing.T, handler http.Handler, credentials string) *httptest.ResponseRecorder {
	t.Helper()
	return postLoginEnvelope(t, handler, prepareEncryptedLogin(t, handler, credentials))
}

func TestLoginRejectsPlaintextReplayAndTamperedPayloads(t *testing.T) {
	repo := &testRepo{state: domain.DefaultState()}
	handler := newAdminTestHandler(t, repo, t.TempDir()).Routes()
	credentials := `{"password":"bootstrap-password"}`
	if response := performRequest(handler, http.MethodPost, "/api/login", credentials, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("plaintext login returned HTTP %d", response.Code)
	}

	sealed := prepareEncryptedLogin(t, handler, credentials)
	if response := postLoginEnvelope(t, handler, sealed); response.Code != http.StatusOK {
		t.Fatalf("valid encrypted login failed: HTTP %d", response.Code)
	}
	if response := postLoginEnvelope(t, handler, sealed); response.Code != http.StatusBadRequest {
		t.Fatalf("replayed login returned HTTP %d", response.Code)
	}
	tampered := prepareEncryptedLogin(t, handler, credentials)
	tampered.Ciphertext[len(tampered.Ciphertext)-1] ^= 1
	if response := postLoginEnvelope(t, handler, tampered); response.Code != http.StatusBadRequest {
		t.Fatalf("tampered ciphertext returned HTTP %d", response.Code)
	}
	rebound := prepareEncryptedLogin(t, handler, credentials)
	rebound.Challenge = prepareEncryptedLogin(t, handler, credentials).Challenge
	if response := postLoginEnvelope(t, handler, rebound); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid challenge binding returned HTTP %d", response.Code)
	}
	if len(repo.state.Events) != 1 || repo.state.Events[0].Action != "管理员登录" {
		t.Fatalf("rejected login was recorded as a success: %+v", repo.state.Events)
	}
}
