package auth

import (
	"errors"
	"testing"
	"time"
)

func TestIssuedLoginChallengeExpires(t *testing.T) {
	protector, err := NewLoginProtector()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	protector.now = func() time.Time { return now }
	_, challenge, err := protector.Issue()
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(challengeLifetime)
	if err := protector.consume(challenge); !errors.Is(err, ErrInvalidLoginEnvelope) {
		t.Fatalf("expired challenge accepted: %v", err)
	}
}
