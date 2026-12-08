package handler

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPOnlyTrustsLocalProxy(t *testing.T) {
	tests := []struct {
		peer      string
		forwarded string
		real      string
		want      string
	}{
		{peer: "192.0.2.10:3456", forwarded: "203.0.113.8", want: "192.0.2.10"},
		{peer: "127.0.0.1:3456", forwarded: "198.51.100.44, 203.0.113.8", want: "203.0.113.8"},
		{peer: "127.0.0.1:3456", forwarded: "198.51.100.44, 203.0.113.8", real: "203.0.113.7", want: "203.0.113.7"},
		{peer: "127.0.0.1:3456", forwarded: "not-an-ip", real: "2001:db8::2", want: "2001:db8::2"},
		{peer: "127.0.0.1:3456", forwarded: "not-an-ip", want: "127.0.0.1"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest("POST", "/api/login", nil)
		r.RemoteAddr = tt.peer
		r.Header.Set("X-Forwarded-For", tt.forwarded)
		r.Header.Set("X-Real-IP", tt.real)
		if got := clientIP(r); got != tt.want {
			t.Errorf("peer %s: got %q, want %q", tt.peer, got, tt.want)
		}
	}
}
