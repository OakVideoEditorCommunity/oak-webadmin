package httpapi

import (
	"net/http/httptest"
	"testing"

	"oak-webadmin/internal/config"
)

func TestTrustedUsernameRequiresEnabledTrustedProxy(t *testing.T) {
	server := &Server{cfg: config.Config{
		HeaderAuthEnabled: true, HeaderAuthName: "X-Oak-User",
		TrustedProxies: []string{"127.0.0.1", "10.0.0.0/8"},
	}}
	for _, test := range []struct {
		name, remote, forwarded string
		want                    string
	}{
		{name: "loopback proxy", remote: "127.0.0.1:1234", want: "alice"},
		{name: "private proxy", remote: "10.2.3.4:1234", want: "alice"},
		{name: "untrusted client", remote: "192.168.1.8:1234"},
		{name: "forwarded header is ignored", remote: "192.168.1.8:1234", forwarded: "127.0.0.1"},
		{name: "ipv6 loopback is not silently trusted", remote: "[::1]:1234"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/session/header", nil)
			r.RemoteAddr = test.remote
			r.Header.Set("X-Oak-User", "alice")
			r.Header.Set("X-Forwarded-For", test.forwarded)
			if got := server.trustedUsername(r); got != test.want {
				t.Fatalf("trustedUsername() = %q, want %q", got, test.want)
			}
		})
	}
	server.cfg.HeaderAuthEnabled = false
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Oak-User", "alice")
	if got := server.trustedUsername(r); got != "" {
		t.Fatalf("disabled header authentication accepted %q", got)
	}
}

func TestUsernameFromClaims(t *testing.T) {
	claims := map[string]any{"preferred_username": "alice", "email": "alice@example.com"}
	username, err := usernameFromClaims(claims, "preferred_username")
	if err != nil || username != "alice" {
		t.Fatalf("usernameFromClaims() = %q, %v", username, err)
	}
	for _, claims := range []map[string]any{
		{}, {"preferred_username": ""}, {"preferred_username": 42}, {"preferred_username": "Alice"},
	} {
		if _, err := usernameFromClaims(claims, "preferred_username"); err == nil {
			t.Fatalf("invalid claims accepted: %#v", claims)
		}
	}
}
