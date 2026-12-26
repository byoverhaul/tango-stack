package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/user"
)

type contextKey int

const authUserContextKey contextKey = iota

const AccessCookieName = "__TANGO_NAME___access"

type AccessTokenValidator interface {
	ValidateAccessToken(string) (auth.Claims, error)
}

type UserResolver interface {
	GetByID(context.Context, int) (*user.User, error)
}

func WithUser(ctx context.Context, account *user.User) context.Context {
	return context.WithValue(ctx, authUserContextKey, account)
}

func UserFromContext(ctx context.Context) (*user.User, bool) {
	account, ok := ctx.Value(authUserContextKey).(*user.User)
	return account, ok && account != nil
}

func JWTAuth(tokens AccessTokenValidator, users UserResolver, logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(AccessCookieName)
			if err != nil || cookie.Value == "" {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			claims, err := tokens.ValidateAccessToken(cookie.Value)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "invalid or expired token")
				return
			}

			account, err := users.GetByID(r.Context(), claims.UserID)
			if err != nil {
				if errors.Is(err, user.ErrNotFound) {
					writeJSONError(w, http.StatusUnauthorized, "unauthorized")
					return
				}

				logger.ErrorContext(r.Context(), "resolve authenticated user failed", "user_id", claims.UserID, "error", err)
				writeJSONError(w, http.StatusServiceUnavailable, "service unavailable")

				return
			}

			if account == nil || account.TokenVersion != claims.TokenVersion || !account.EmailVerified() {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), account)))
		})
	}
}

func AdminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		account, ok := UserFromContext(r.Context())
		if !ok || !account.IsAdmin() {
			writeJSONError(w, http.StatusForbidden, "forbidden")
			return
		}

		next.ServeHTTP(w, r)
	})
}
