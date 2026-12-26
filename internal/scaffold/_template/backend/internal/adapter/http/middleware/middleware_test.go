package middleware

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRateLimiterBoundsEntriesAndResetsAfterWindow(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	limiter := NewRateLimiter(2, time.Minute, nil)
	limiter.maxEntries = 3
	limiter.now = func() time.Time { return now }

	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := range 5 {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		req.RemoteAddr = fmt.Sprintf("10.0.0.%d:1234", i+1)

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("ip %d status = %d, want %d", i+1, rec.Code, http.StatusOK)
		}

		now = now.Add(time.Second)
	}

	if len(limiter.entries) > limiter.maxEntries {
		t.Fatalf("entries = %d, exceeds max %d", len(limiter.entries), limiter.maxEntries)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = "10.0.0.5:4321"

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("2nd request status = %d, want %d", rec.Code, http.StatusOK)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd request status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}

	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}

	now = now.Add(time.Minute)

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("post-window request status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestSecurityHeadersSetsDefaults(t *testing.T) {
	handler := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}

	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q, want DENY", got)
	}

	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("Content-Security-Policy = %q", got)
	}
}

func TestRequestLoggerValidatesRequestID(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := RequestLogger(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	validReq := httptest.NewRequest(http.MethodGet, "/", nil)
	validReq.Header.Set("X-Request-ID", "req_123-abc.456")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, validReq)

	if got := rec.Header().Get("X-Request-ID"); got != "req_123-abc.456" {
		t.Fatalf("valid X-Request-ID = %q", got)
	}

	for _, bad := range []string{"bad value", "bad\r\nid", strings.Repeat("a", maxRequestIDLength+1)} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-ID", bad)

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if got := rec.Header().Get("X-Request-ID"); got == "" || got == bad {
			t.Fatalf("expected invalid request id %q to be replaced, got %q", bad, got)
		}
	}
}

func TestCrossOriginProtectionRejectsUntrustedCrossSiteRequests(t *testing.T) {
	handler := CrossOriginProtection("https://app.example.com")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	blocked := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	blocked.Header.Set("Sec-Fetch-Site", "cross-site")
	blocked.Header.Set("Origin", "https://evil.example.com")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, blocked)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site status = %d, want %d", rec.Code, http.StatusForbidden)
	}

	trusted := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	trusted.Header.Set("Sec-Fetch-Site", "cross-site")
	trusted.Header.Set("Origin", "https://app.example.com")

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, trusted)

	if rec.Code != http.StatusOK {
		t.Fatalf("trusted origin status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRequestLoggerOutsideRecoverPreservesRequestIDOnPanic(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := Chain(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("boom")
		}),
		RequestLogger(logger),
		Recover(logger),
	)

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	req.Header.Set("X-Request-ID", "req-panic-1")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	if got := rec.Header().Get("X-Request-ID"); got != "req-panic-1" {
		t.Fatalf("X-Request-ID = %q, want req-panic-1", got)
	}
}
