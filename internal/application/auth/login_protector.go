// Package auth protects administrator login requests before credentials are verified.
package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	challengeLifetime = 2 * time.Minute
	challengePayload  = 8 + 16
	challengeSize     = challengePayload + sha256.Size
	maxUsedChallenges = 16384
	maxLoginPlaintext = 32 << 10
	gcmNonceSize      = 12
	gcmTagSize        = 16
)

// ErrInvalidLoginEnvelope is returned for malformed, expired, reused, or undecryptable requests.
var ErrInvalidLoginEnvelope = errors.New("invalid encrypted login")

// ErrLoginBusy indicates that the replay cache has reached its capacity.
var ErrLoginBusy = errors.New("login replay cache is full")

// LoginProtector issues one-use challenges and opens encrypted login credentials.
type LoginProtector struct {
	privateKey   *rsa.PrivateKey
	publicKey    string
	challengeKey [32]byte
	now          func() time.Time

	mu           sync.Mutex
	used         map[string]time.Time
	cleanupAfter time.Time
}

// NewLoginProtector creates server-local keys for encrypted login requests.
func NewLoginProtector() (*LoginProtector, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate login RSA key: %w", err)
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("encode login public key: %w", err)
	}
	protector := &LoginProtector{
		privateKey: key,
		publicKey:  base64.StdEncoding.EncodeToString(public),
		now:        time.Now,
		used:       make(map[string]time.Time),
	}
	if _, err := rand.Read(protector.challengeKey[:]); err != nil {
		return nil, fmt.Errorf("generate login challenge key: %w", err)
	}
	return protector, nil
}

// Issue returns the SPKI public key and a signed, short-lived challenge.
func (p *LoginProtector) Issue() (publicKey, challenge string, err error) {
	var raw [challengeSize]byte
	binary.BigEndian.PutUint64(raw[:8], uint64(p.now().Add(challengeLifetime).Unix()))
	if _, err := rand.Read(raw[8:challengePayload]); err != nil {
		return "", "", err
	}
	copy(raw[challengePayload:], p.challengeMAC(raw[:challengePayload]))
	return p.publicKey, base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

// Open consumes the challenge and decrypts the envelope with RSA-OAEP and AES-256-GCM.
func (p *LoginProtector) Open(challenge string, wrappedKey, iv, ciphertext []byte) ([]byte, error) {
	if len(wrappedKey) != p.privateKey.Size() || len(iv) != gcmNonceSize ||
		len(ciphertext) <= gcmTagSize || len(ciphertext) > maxLoginPlaintext+gcmTagSize {
		return nil, ErrInvalidLoginEnvelope
	}
	if err := p.consume(challenge); err != nil {
		return nil, err
	}
	key, err := rsa.DecryptOAEP(sha256.New(), nil, p.privateKey, wrappedKey, nil)
	if err != nil || len(key) != 32 {
		return nil, ErrInvalidLoginEnvelope
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrInvalidLoginEnvelope
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrInvalidLoginEnvelope
	}
	plaintext, err := aead.Open(nil, iv, ciphertext, []byte(challenge))
	if err != nil {
		return nil, ErrInvalidLoginEnvelope
	}
	return plaintext, nil
}

func (p *LoginProtector) challengeMAC(payload []byte) []byte {
	mac := hmac.New(sha256.New, p.challengeKey[:])
	_, _ = mac.Write(payload)
	return mac.Sum(nil)
}

func (p *LoginProtector) consume(challenge string) error {
	if len(challenge) != base64.RawURLEncoding.EncodedLen(challengeSize) {
		return ErrInvalidLoginEnvelope
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
	if err != nil || len(raw) != challengeSize || !hmac.Equal(raw[challengePayload:], p.challengeMAC(raw[:challengePayload])) {
		return ErrInvalidLoginEnvelope
	}
	now := p.now()
	expiry := time.Unix(int64(binary.BigEndian.Uint64(raw[:8])), 0)
	if !now.Before(expiry) || expiry.After(now.Add(challengeLifetime)) {
		return ErrInvalidLoginEnvelope
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if !now.Before(p.cleanupAfter) {
		for token, expiresAt := range p.used {
			if !now.Before(expiresAt) {
				delete(p.used, token)
			}
		}
		p.cleanupAfter = now.Add(time.Second)
	}
	if _, used := p.used[challenge]; used {
		return ErrInvalidLoginEnvelope
	}
	if len(p.used) >= maxUsedChallenges {
		return ErrLoginBusy
	}
	p.used[challenge] = expiry
	return nil
}
