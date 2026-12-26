package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	dto "__TANGO_MODULE__/internal/adapter/http/dto/auth"
	"__TANGO_MODULE__/internal/adapter/http/middleware"
	appauth "__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/user"
)

type AuthService interface {
	Register(context.Context, *user.User) error
	Login(context.Context, string, string) (*appauth.Tokens, error)
	Refresh(context.Context, string) (*appauth.Tokens, error)
	Logout(context.Context, string) error
	VerifyEmail(context.Context, string) error
	ResendVerification(context.Context, string) error
	SendVerificationForUser(context.Context, int) error
	Me(context.Context, int) (*user.User, error)
}

const (
	loginFailureLimit  = 10
	loginFailureWindow = time.Minute
)

type AuthHandler struct {
	auth                AuthService
	cookies             CookieConfig
	logger              *slog.Logger
	loginFailureLimiter *middleware.RateLimiter
}

func NewAuthHandler(service AuthService, cookies CookieConfig, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{
		auth:                service,
		cookies:             cookies,
		logger:              logger,
		loginFailureLimiter: middleware.NewRateLimiter(loginFailureLimit, loginFailureWindow, nil),
	}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	account := user.User{Username: req.Username, Email: req.Email, Password: req.Password}
	if err := h.auth.Register(r.Context(), &account); err != nil {
		if errors.Is(err, user.ErrInvalidInput) || errors.Is(err, user.ErrDuplicateEmail) || errors.Is(err, user.ErrDuplicateUsername) {
			writeDomainError(w, err)
			return
		}

		h.logger.ErrorContext(r.Context(), "register failed", "error", err)
		writeDomainError(w, err)

		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id": account.ID, "username": account.Username, "email": account.Email,
		"message": "check your email to verify your account",
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	accountKey := user.NormalizeEmail(req.Email)
	if accountKey != "" && h.loginFailureLimiter != nil {
		if allowed, retryAfter := h.loginFailureLimiter.IsAllowed(accountKey); !allowed {
			middleware.WriteRateLimitError(w, retryAfter)
			return
		}
	}

	tokens, err := h.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, appauth.ErrInvalidCredentials):
			if accountKey != "" && h.loginFailureLimiter != nil {
				h.loginFailureLimiter.Record(accountKey)
			}

			writeError(w, http.StatusUnauthorized, "invalid credentials")
		case errors.Is(err, appauth.ErrEmailUnverified):
			writeError(w, http.StatusForbidden, "email is not verified")
		default:
			h.logger.ErrorContext(r.Context(), "login failed", "error", err)
			writeDomainError(w, err)
		}

		return
	}

	setSessionCookies(w, tokens, h.cookies)
	writeJSON(w, http.StatusOK, map[string]string{"message": "authenticated"})
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	refreshToken := readRefreshCookie(r)
	if refreshToken == "" {
		writeError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}

	tokens, err := h.auth.Refresh(r.Context(), refreshToken)
	if err != nil {
		if errors.Is(err, appauth.ErrInvalidToken) || errors.Is(err, appauth.ErrUnauthorized) {
			writeError(w, http.StatusUnauthorized, "invalid refresh token")
			return
		}

		h.logger.ErrorContext(r.Context(), "refresh failed", "error", err)
		writeDomainError(w, err)

		return
	}

	setSessionCookies(w, tokens, h.cookies)
	writeJSON(w, http.StatusOK, map[string]string{"message": "refreshed"})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.Logout(r.Context(), readRefreshCookie(r)); err != nil {
		h.logger.ErrorContext(r.Context(), "logout failed", "error", err)
		writeDomainError(w, err)

		return
	}

	clearSessionCookies(w, h.cookies)
	writeJSON(w, http.StatusOK, map[string]string{"message": "logged out"})
}

func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req dto.VerifyEmailRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	if err := h.auth.VerifyEmail(r.Context(), req.Token); err != nil {
		if errors.Is(err, appauth.ErrInvalidToken) {
			writeError(w, http.StatusBadRequest, "invalid or expired verification token")
			return
		}

		h.logger.ErrorContext(r.Context(), "verify email failed", "error", err)
		writeDomainError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "email verified"})
}

func (h *AuthHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	var req dto.ResendVerificationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	if err := h.auth.ResendVerification(r.Context(), req.Email); err != nil {
		h.logger.ErrorContext(r.Context(), "resend verification failed", "error", err)
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "if the account requires verification, an email has been sent"})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	account, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	writeJSON(w, http.StatusOK, dto.MeResponse{
		ID: account.ID, Username: account.Username, Email: account.Email, Role: string(account.Role),
		EmailVerified: account.EmailVerified(), PendingEmail: account.PendingEmail,
	})
}
