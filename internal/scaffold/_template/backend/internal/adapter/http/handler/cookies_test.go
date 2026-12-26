package handler

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"__TANGO_MODULE__/internal/adapter/http/middleware"
	appauth "__TANGO_MODULE__/internal/auth"
)

type sessionServiceFake struct {
	authServiceFake

	refreshedWith string
	loggedOutWith string
}

func (*sessionServiceFake) tokens() *appauth.Tokens {
	now := time.Now()

	return &appauth.Tokens{
		AccessToken: "access-token", AccessExpiresAt: now.Add(time.Minute),
		RefreshToken: "refresh-token", RefreshExpiresAt: now.Add(time.Hour),
	}
}

func (s *sessionServiceFake) Login(context.Context, string, string) (*appauth.Tokens, error) {
	return s.tokens(), nil
}

func (s *sessionServiceFake) Refresh(_ context.Context, token string) (*appauth.Tokens, error) {
	s.refreshedWith = token
	return s.tokens(), nil
}

func (s *sessionServiceFake) Logout(_ context.Context, token string) error {
	s.loggedOutWith = token
	return nil
}

func newSessionHandler(service AuthService) *AuthHandler {
	return NewAuthHandler(service, CookieConfig{Secure: true}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func cookiesByName(recorder *httptest.ResponseRecorder) map[string]*http.Cookie {
	cookies := make(map[string]*http.Cookie)
	for _, cookie := range recorder.Result().Cookies() {
		cookies[cookie.Name] = cookie
	}

	return cookies
}

func TestLoginSetsSessionCookiesWithoutExposingTokens(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"a@example.com","password":"long-password"}`))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	newSessionHandler(&sessionServiceFake{}).Login(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}

	if body := recorder.Body.String(); strings.Contains(body, "access-token") || strings.Contains(body, "refresh-token") {
		t.Fatalf("response body exposes a token: %s", body)
	}

	cookies := cookiesByName(recorder)

	tests := []struct {
		name     string
		path     string
		httpOnly bool
	}{
		{middleware.AccessCookieName, "/", true},
		{refreshCookieName, refreshCookiePath, true},
		{middleware.CSRFCookieName, "/", false},
	}
	for _, test := range tests {
		cookie := cookies[test.name]
		if cookie == nil || cookie.Value == "" {
			t.Fatalf("missing cookie %q", test.name)
		}

		if cookie.Path != test.path || cookie.HttpOnly != test.httpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
			t.Fatalf("unexpected attributes for %q: %+v", test.name, cookie)
		}
	}
}

func TestRefreshReadsTokenFromCookie(t *testing.T) {
	service := &sessionServiceFake{}

	recorder := httptest.NewRecorder()
	newSessionHandler(service).Refresh(recorder, httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil))

	if recorder.Code != http.StatusUnauthorized || service.refreshedWith != "" {
		t.Fatalf("missing cookie: status = %d, token = %q", recorder.Code, service.refreshedWith)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	request.AddCookie(&http.Cookie{Name: refreshCookieName, Value: "old-refresh"})

	recorder = httptest.NewRecorder()
	newSessionHandler(service).Refresh(recorder, request)

	if recorder.Code != http.StatusOK || service.refreshedWith != "old-refresh" {
		t.Fatalf("status = %d, token = %q", recorder.Code, service.refreshedWith)
	}

	if cookie := cookiesByName(recorder)[refreshCookieName]; cookie == nil || cookie.Value != "refresh-token" {
		t.Fatalf("refresh cookie was not rotated: %+v", cookie)
	}
}

func TestLogoutRevokesAndClearsSession(t *testing.T) {
	service := &sessionServiceFake{}
	request := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	request.AddCookie(&http.Cookie{Name: refreshCookieName, Value: "old-refresh"})

	recorder := httptest.NewRecorder()
	newSessionHandler(service).Logout(recorder, request)

	if recorder.Code != http.StatusOK || service.loggedOutWith != "old-refresh" {
		t.Fatalf("status = %d, token = %q", recorder.Code, service.loggedOutWith)
	}

	cookies := cookiesByName(recorder)
	for _, name := range []string{middleware.AccessCookieName, refreshCookieName, middleware.CSRFCookieName} {
		if cookie := cookies[name]; cookie == nil || cookie.MaxAge >= 0 {
			t.Fatalf("cookie %q was not cleared: %+v", name, cookie)
		}
	}
}
