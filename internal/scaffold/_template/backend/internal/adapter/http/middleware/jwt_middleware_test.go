package middleware

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/user"
)

type tokenValidatorFake struct {
	claims auth.Claims
	err    error
}

func (v tokenValidatorFake) ValidateAccessToken(string) (auth.Claims, error) {
	return v.claims, v.err
}

type userResolverFake struct {
	account *user.User
	err     error
}

func (r userResolverFake) GetByID(context.Context, int) (*user.User, error) {
	return r.account, r.err
}

func TestJWTAuthResolvesCurrentUserAndRejectsStaleOrDeletedAccounts(t *testing.T) {
	verified := time.Now()

	tests := []struct {
		name     string
		resolver userResolverFake
		claims   auth.Claims
		want     int
		wantLog  bool
	}{
		{
			name:     "valid",
			resolver: userResolverFake{account: &user.User{ID: 1, TokenVersion: 2, EmailVerifiedAt: &verified}},
			claims:   auth.Claims{UserID: 1, TokenVersion: 2},
			want:     http.StatusOK,
		},
		{
			name:     "stale version",
			resolver: userResolverFake{account: &user.User{ID: 1, TokenVersion: 3, EmailVerifiedAt: &verified}},
			claims:   auth.Claims{UserID: 1, TokenVersion: 2},
			want:     http.StatusUnauthorized,
		},
		{
			name:     "deleted",
			resolver: userResolverFake{err: user.ErrNotFound},
			claims:   auth.Claims{UserID: 1, TokenVersion: 2},
			want:     http.StatusUnauthorized,
		},
		{
			name:     "unverified",
			resolver: userResolverFake{account: &user.User{ID: 1, TokenVersion: 2}},
			claims:   auth.Claims{UserID: 1, TokenVersion: 2},
			want:     http.StatusUnauthorized,
		},
		{
			name:     "database failure",
			resolver: userResolverFake{err: errors.New("too many connections")},
			claims:   auth.Claims{UserID: 1, TokenVersion: 2},
			want:     http.StatusServiceUnavailable,
			wantLog:  true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer

			logger := slog.New(slog.NewTextHandler(&logs, nil))
			handler := JWTAuth(tokenValidatorFake{claims: test.claims}, test.resolver, logger)(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
				}),
			)

			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.AddCookie(&http.Cookie{Name: AccessCookieName, Value: "token"})

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}

			if test.wantLog && !strings.Contains(logs.String(), "too many connections") {
				t.Fatalf("expected lookup error to be logged, got %q", logs.String())
			}

			if !test.wantLog && logs.Len() != 0 {
				t.Fatalf("unexpected log output: %q", logs.String())
			}
		})
	}
}

func TestAdminOnly(t *testing.T) {
	tests := []struct {
		role user.Role
		want int
	}{
		{user.RoleAdmin, http.StatusOK},
		{user.RoleUser, http.StatusForbidden},
	}
	for _, test := range tests {
		handler := AdminOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request = request.WithContext(WithUser(request.Context(), &user.User{Role: test.role}))

		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		if recorder.Code != test.want {
			t.Fatalf("role %q status = %d, want %d", test.role, recorder.Code, test.want)
		}
	}
}
