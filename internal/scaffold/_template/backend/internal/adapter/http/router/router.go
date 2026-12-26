package router

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"__TANGO_MODULE__/internal/adapter/http/handler"
	"__TANGO_MODULE__/internal/adapter/http/middleware"
)

type ReadinessCheck func(context.Context) error

type Dependencies struct {
	Users          handler.UserService
	Auth           handler.AuthService
	Tokens         middleware.AccessTokenValidator
	Logger         *slog.Logger
	Readiness      ReadinessCheck
	Cookies        handler.CookieConfig
	FrontendURL    string
	TrustedProxies []netip.Prefix
}

func New(deps Dependencies) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	mux := http.NewServeMux()
	registerHealthRoutes(mux, deps.Readiness)
	registerAPIRoutes(mux, deps, logger)

	return middleware.Chain(
		mux,
		middleware.SecurityHeaders,
		middleware.CORS(deps.FrontendURL),
		middleware.RequestLogger(logger),
		middleware.Recover(logger),
		middleware.CrossOriginProtection(deps.FrontendURL),
		middleware.RejectEncodedBodies,
	)
}

func registerHealthRoutes(mux *http.ServeMux, readiness ReadinessCheck) {
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		writeStatusJSON(w, http.StatusOK, "ok")
	})

	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if readiness != nil {
			readyCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()

			if err := readiness(readyCtx); err != nil {
				writeStatusJSON(w, http.StatusServiceUnavailable, "unavailable")
				return
			}
		}

		writeStatusJSON(w, http.StatusOK, "ok")
	})
}

func registerAPIRoutes(mux *http.ServeMux, deps Dependencies, logger *slog.Logger) {
	registerLimiter := middleware.NewRateLimiter(5, time.Minute, deps.TrustedProxies).Middleware
	authLimiter := middleware.NewRateLimiter(20, time.Minute, deps.TrustedProxies).Middleware
	sensitiveUserLimiter := middleware.NewRateLimiter(10, time.Minute, deps.TrustedProxies).MiddlewareByKey(func(r *http.Request) string {
		if account, ok := middleware.UserFromContext(r.Context()); ok {
			return "user:" + strconv.Itoa(account.ID)
		}

		return ""
	})
	sessionRequired := func(next http.Handler) http.Handler {
		return middleware.Chain(next, middleware.CSRFProtect, middleware.JWTAuth(deps.Tokens, deps.Users, logger))
	}

	authHandler := handler.NewAuthHandler(deps.Auth, deps.Cookies, logger)
	mux.Handle("POST /api/auth/register", registerLimiter(http.HandlerFunc(authHandler.Register)))
	mux.Handle("POST /api/auth/login", authLimiter(http.HandlerFunc(authHandler.Login)))
	mux.Handle("POST /api/auth/refresh", authLimiter(middleware.CSRFProtect(http.HandlerFunc(authHandler.Refresh))))
	mux.Handle("POST /api/auth/logout", middleware.CSRFProtect(http.HandlerFunc(authHandler.Logout)))
	mux.Handle("POST /api/auth/verify-email", authLimiter(http.HandlerFunc(authHandler.VerifyEmail)))
	mux.Handle("POST /api/auth/resend-verification", registerLimiter(http.HandlerFunc(authHandler.ResendVerification)))

	mux.Handle("GET /api/auth/me", sessionRequired(http.HandlerFunc(authHandler.Me)))

	userHandler := handler.NewUserHandler(deps.Users, deps.Auth, deps.Cookies, logger)
	mux.Handle("PATCH /api/users/me", sessionRequired(http.HandlerFunc(userHandler.UpdateSelf)))
	mux.Handle("PUT /api/users/me/password", sessionRequired(sensitiveUserLimiter(http.HandlerFunc(userHandler.ChangePassword))))
	mux.Handle("DELETE /api/users/me", sessionRequired(sensitiveUserLimiter(http.HandlerFunc(userHandler.DeleteSelf))))

	adminOnly := func(h http.HandlerFunc) http.Handler {
		return middleware.Chain(h, sessionRequired, middleware.AdminOnly)
	}

	mux.Handle("GET /api/users", adminOnly(userHandler.GetUsers))
	mux.Handle("GET /api/users/{$}", adminOnly(userHandler.GetUsers))
	mux.Handle("POST /api/users", adminOnly(userHandler.CreateUser))
	mux.Handle("POST /api/users/{$}", adminOnly(userHandler.CreateUser))
	mux.Handle("GET /api/users/{id}", adminOnly(userHandler.GetUserByID))
	mux.Handle("PUT /api/users/{id}", adminOnly(userHandler.UpdateUser))
	mux.Handle("PUT /api/users/{id}/role", adminOnly(userHandler.ChangeRole))
	mux.Handle("DELETE /api/users/{id}", adminOnly(userHandler.DeleteUser))
}

func writeStatusJSON(w http.ResponseWriter, status int, value string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": value})
}
