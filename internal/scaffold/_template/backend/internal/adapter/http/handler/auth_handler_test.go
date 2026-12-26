package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	dto "__TANGO_MODULE__/internal/adapter/http/dto/user"
	appauth "__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/user"
)

type authServiceFake struct{}

func (authServiceFake) Register(_ context.Context, account *user.User) error {
	account.ID = 42
	return nil
}

func (authServiceFake) Login(context.Context, string, string) (*appauth.Tokens, error) {
	return nil, nil
}

func (authServiceFake) Refresh(context.Context, string) (*appauth.Tokens, error) {
	return nil, nil
}

func (authServiceFake) Logout(context.Context, string) error               { return nil }
func (authServiceFake) VerifyEmail(context.Context, string) error          { return nil }
func (authServiceFake) ResendVerification(context.Context, string) error   { return nil }
func (authServiceFake) SendVerificationForUser(context.Context, int) error { return nil }

func (authServiceFake) Me(context.Context, int) (*user.User, error) {
	return nil, nil
}

func TestRegisterResponseCompatibility(t *testing.T) {
	authHandler := NewAuthHandler(
		authServiceFake{},
		CookieConfig{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	request := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBufferString(
		`{"username":"rifki","email":"rifki@example.com","password":"long-password"}`,
	))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")

	recorder := httptest.NewRecorder()
	authHandler.Register(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d", recorder.Code)
	}

	var body map[string]any
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}

	if body["id"] != float64(42) || body["username"] != "rifki" || body["email"] != "rifki@example.com" {
		t.Fatalf("response = %+v", body)
	}
}

func TestRegisterRejectsUnknownJSONFields(t *testing.T) {
	authHandler := NewAuthHandler(
		authServiceFake{},
		CookieConfig{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	request := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBufferString(
		`{"username":"rifki","email":"rifki@example.com","password":"long-password","role":"admin"}`,
	))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	authHandler.Register(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestRegisterRejectsOversizedBody(t *testing.T) {
	authHandler := NewAuthHandler(
		authServiceFake{},
		CookieConfig{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	oversized := `{"username":"` + strings.Repeat("a", maxJSONBodyBytes+1) + `"}`
	request := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBufferString(oversized))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	authHandler.Register(recorder, request)

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestProfileValuesSupportsPartialUpdates(t *testing.T) {
	username := "new-name"

	gotUsername, gotEmail := profileValues(
		dto.UpdateUserRequest{Username: &username},
		&user.User{Username: "old-name", Email: "user@example.com"},
	)
	if gotUsername != username || gotEmail != "user@example.com" {
		t.Fatalf("profile values = %q, %q", gotUsername, gotEmail)
	}
}

type invalidLoginAuthFake struct {
	authServiceFake
	calls int
}

func (f *invalidLoginAuthFake) Login(context.Context, string, string) (*appauth.Tokens, error) {
	f.calls++
	return nil, appauth.ErrInvalidCredentials
}

func TestLoginThrottlesRepeatedFailedAttemptsPerEmail(t *testing.T) {
	authService := &invalidLoginAuthFake{}
	authHandler := NewAuthHandler(
		authService,
		CookieConfig{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	for i := range loginFailureLimit {
		request := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(
			`{"email":"Victim@Example.com","password":"wrong-password"}`,
		))
		request.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		authHandler.Login(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want %d", i+1, recorder.Code, http.StatusUnauthorized)
		}
	}

	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(
		`{"email":"victim@example.com","password":"wrong-password"}`,
	))
	request.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	authHandler.Login(recorder, request)

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("throttled status = %d, want %d", recorder.Code, http.StatusTooManyRequests)
	}

	if recorder.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on throttled login")
	}

	if authService.calls != loginFailureLimit {
		t.Fatalf("auth calls = %d, want %d (must short-circuit before bcrypt)", authService.calls, loginFailureLimit)
	}
}
