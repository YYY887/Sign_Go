package handler

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientIP trusts forwarding headers only when the direct peer is loopback.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "未知"
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "未知"
	}
	peer = peer.Unmap()
	if peer.IsLoopback() {
		forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for _, candidate := range []string{r.Header.Get("X-Real-IP"), forwarded[len(forwarded)-1]} {
			if address, err := netip.ParseAddr(strings.TrimSpace(candidate)); err == nil {
				return address.Unmap().String()
			}
		}
	}
	return peer.String()
}
