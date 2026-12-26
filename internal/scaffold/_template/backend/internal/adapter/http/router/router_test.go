package router

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"__TANGO_MODULE__/internal/adapter/http/middleware"
	appauth "__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/user"
)

type usersFake struct {
	verified time.Time
}

func (*usersFake) Create(context.Context, *user.User) error { return nil }
func (u *usersFake) List(_ context.Context, opts user.ListOptions) (user.ListResult, error) {
	result := user.ListResult{
		Users: []*user.User{{ID: 2, Role: user.RoleUser, EmailVerifiedAt: &u.verified}},
	}

	if opts.IncludeTotal {
		total := int64(1)
		result.Total = &total
	}

	return result, nil
}
func (u *usersFake) GetByID(_ context.Context, id int) (*user.User, error) {
	role := user.Role(user.RoleUser)
	if id == 1 {
		role = user.RoleAdmin
	}

	return &user.User{
		ID: id, Username: "user_name", Email: "user@example.com", Role: role,
		TokenVersion: 1, EmailVerifiedAt: &u.verified,
	}, nil
}
func (*usersFake) UpdateProfile(_ context.Context, id int, username, email string) (*user.User, error) {
	return &user.User{ID: id, Username: username, Email: email}, nil
}
func (*usersFake) ChangePassword(context.Context, int, string, string) error { return nil }
func (*usersFake) ChangeRole(context.Context, int, int, string) error        { return nil }
func (*usersFake) Delete(context.Context, int, int) error                    { return nil }
func (*usersFake) DeleteSelf(context.Context, int, string) error             { return nil }

type authFake struct{}

func (authFake) Register(context.Context, *user.User) error { return nil }
func (authFake) Login(context.Context, string, string) (*appauth.Tokens, error) {
	now := time.Now()

	return &appauth.Tokens{
		AccessToken: "access", AccessExpiresAt: now.Add(time.Minute),
		RefreshToken: "refresh", RefreshExpiresAt: now.Add(time.Hour),
	}, nil
}
func (authFake) Refresh(context.Context, string) (*appauth.Tokens, error) { return nil, nil }
func (authFake) Logout(context.Context, string) error                     { return nil }
func (authFake) VerifyEmail(context.Context, string) error                { return nil }
func (authFake) ResendVerification(context.Context, string) error         { return nil }
func (authFake) SendVerificationForUser(context.Context, int) error       { return nil }
func (authFake) Me(context.Context, int) (*user.User, error)              { return nil, nil }

type tokensFake struct{}

func (tokensFake) ValidateAccessToken(token string) (appauth.Claims, error) {
	if token == "admin" {
		return appauth.Claims{UserID: 1, TokenVersion: 1}, nil
	}

	return appauth.Claims{UserID: 2, TokenVersion: 1}, nil
}

func newTestHandler(readiness ReadinessCheck) http.Handler {
	return New(Dependencies{
		Users:     &usersFake{verified: time.Now()},
		Auth:      authFake{},
		Tokens:    tokensFake{},
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Readiness: readiness,
	})
}

func addSession(r *http.Request, accessToken string) {
	r.AddCookie(&http.Cookie{Name: middleware.AccessCookieName, Value: accessToken})
	r.AddCookie(&http.Cookie{Name: middleware.CSRFCookieName, Value: "csrf"})
	r.Header.Set(middleware.CSRFHeaderName, "csrf")
}

func TestSessionRoutesRejectMissingCSRFToken(t *testing.T) {
	request := httptest.NewRequest(http.MethodPatch, "/api/users/me", bytes.NewBufferString(`{"username":"new_name"}`))
	request.Header.Set("Content-Type", "application/json")
	addSession(request, "user")
	request.Header.Del(middleware.CSRFHeaderName)

	recorder := httptest.NewRecorder()
	newTestHandler(nil).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestUserRouteAuthorizationMatrix(t *testing.T) {
	h := newTestHandler(nil)

	tests := []struct {
		name   string
		method string
		path   string
		token  string
		body   string
		want   int
	}{
		{"logout without csrf token", http.MethodPost, "/api/auth/logout", "", "", http.StatusForbidden},
		{"logout", http.MethodPost, "/api/auth/logout", "user", "", http.StatusOK},
		{"anonymous admin list", http.MethodGet, "/api/users", "", "", http.StatusUnauthorized},
		{"normal user admin list", http.MethodGet, "/api/users", "user", "", http.StatusForbidden},
		{"admin list", http.MethodGet, "/api/users", "admin", "", http.StatusOK},
		{"admin list with trailing slash", http.MethodGet, "/api/users/", "admin", "", http.StatusOK},
		{"admin get by id", http.MethodGet, "/api/users/2", "admin", "", http.StatusOK},
		{"normal user self update", http.MethodPatch, "/api/users/me", "user", `{"username":"new_name"}`, http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, bytes.NewBufferString(test.body))
			if test.token != "" {
				addSession(request, test.token)
			}

			if test.body != "" {
				request.Header.Set("Content-Type", "application/json")
			}

			recorder := httptest.NewRecorder()
			h.ServeHTTP(recorder, request)

			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}
		})
	}
}

func TestHealthRoutes(t *testing.T) {
	okHandler := newTestHandler(func(context.Context) error { return nil })

	for _, path := range []string{"/health/live", "/health/ready"} {
		rec := httptest.NewRecorder()
		okHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, http.StatusOK)
		}
	}

	unreadyHandler := newTestHandler(func(context.Context) error { return errors.New("db down") })
	rec := httptest.NewRecorder()
	unreadyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/health/ready status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestCompressedRequestBodiesAreRejected(t *testing.T) {
	h := newTestHandler(nil)

	for _, encoding := range []string{"br", "zstd", "gzip", "deflate", "gzip, br"} {
		t.Run(encoding, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/auth/logout", bytes.NewBufferString(`{}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Content-Encoding", encoding)

			recorder := httptest.NewRecorder()
			h.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnsupportedMediaType)
			}
		})
	}
}

func TestIdentityContentEncodingIsAccepted(t *testing.T) {
	h := newTestHandler(nil)

	request := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	addSession(request, "user")
	request.Header.Set("Content-Encoding", "Identity")

	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestHandlerPanicReturnsServerError(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := middleware.Recover(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	for range 2 {
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))

		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
		}
	}
}

func TestAuthMeIsNotRateLimitedWhileLoginIs(t *testing.T) {
	h := newTestHandler(nil)

	for i := range 25 {
		request := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		addSession(request, "user")

		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("me request %d status = %d, want %d", i+1, recorder.Code, http.StatusOK)
		}
	}

	for i := range 20 {
		request := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"user@example.com","password":"long-password"}`))
		request.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("login request %d status = %d, want %d", i+1, recorder.Code, http.StatusOK)
		}
	}

	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"user@example.com","password":"long-password"}`))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("21st login status = %d, want %d", recorder.Code, http.StatusTooManyRequests)
	}
}
