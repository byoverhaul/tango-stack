package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("fd00::/8")}

	cases := []struct {
		name       string
		remoteAddr string
		forwarded  []string
		trusted    []netip.Prefix
		want       string
	}{
		{"direct client", "203.0.113.9:1234", nil, trusted, "203.0.113.9"},
		{"untrusted peer cannot spoof", "203.0.113.9:1234", []string{"198.51.100.1"}, trusted, "203.0.113.9"},
		{"no proxies are trusted by default", "172.18.0.5:1234", []string{"198.51.100.1"}, nil, "172.18.0.5"},
		{"trusted peer forwards client", "172.18.0.5:1234", []string{"198.51.100.1"}, trusted, "198.51.100.1"},
		{"spoofed leading hop is ignored", "172.18.0.5:1234", []string{"1.1.1.1, 198.51.100.1"}, trusted, "198.51.100.1"},
		{"trusted hops are skipped", "172.18.0.5:1234", []string{"198.51.100.1, 172.18.0.2"}, trusted, "198.51.100.1"},
		{"repeated headers form one chain", "172.18.0.5:1234", []string{"1.1.1.1", "198.51.100.1"}, trusted, "198.51.100.1"},
		{"malformed hop stops the walk", "172.18.0.5:1234", []string{"198.51.100.1, nonsense"}, trusted, "172.18.0.5"},
		{"trusted peer without header", "172.18.0.5:1234", nil, trusted, "172.18.0.5"},
		{"mapped IPv4 peer", "[::ffff:172.18.0.5]:1234", []string{"198.51.100.1"}, trusted, "198.51.100.1"},
		{"IPv6 client", "[fd00::5]:1234", []string{"2001:db8::1"}, trusted, "2001:db8::1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
			req.RemoteAddr = tc.remoteAddr
			req.Header["X-Forwarded-For"] = tc.forwarded

			if got := clientIP(req, tc.trusted); got != tc.want {
				t.Fatalf("clientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRateLimiterSeparatesClientsBehindTrustedProxy(t *testing.T) {
	limiter := NewRateLimiter(1, time.Minute, []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")})
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	send := func(client string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		req.RemoteAddr = "172.18.0.5:1234"
		req.Header.Set("X-Forwarded-For", client)

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		return rec.Code
	}

	if got := send("198.51.100.1"); got != http.StatusOK {
		t.Fatalf("first client status = %d, want %d", got, http.StatusOK)
	}

	if got := send("198.51.100.2"); got != http.StatusOK {
		t.Fatalf("second client status = %d, want %d", got, http.StatusOK)
	}

	if got := send("198.51.100.1"); got != http.StatusTooManyRequests {
		t.Fatalf("repeated client status = %d, want %d", got, http.StatusTooManyRequests)
	}
}
