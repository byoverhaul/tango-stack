package handler

import (
	"crypto/rand"
	"net/http"
	"time"

	"__TANGO_MODULE__/internal/adapter/http/middleware"
	appauth "__TANGO_MODULE__/internal/auth"
)

const (
	refreshCookieName = "__TANGO_NAME___refresh"
	refreshCookiePath = "/api/auth"
)

type CookieConfig struct {
	Secure bool
}

func setSessionCookies(w http.ResponseWriter, tokens *appauth.Tokens, cfg CookieConfig) {
	writeSessionCookie(w, cfg, http.Cookie{
		Name: middleware.AccessCookieName, Value: tokens.AccessToken, Path: "/",
		Expires: tokens.AccessExpiresAt, HttpOnly: true,
	})
	writeSessionCookie(w, cfg, http.Cookie{
		Name: refreshCookieName, Value: tokens.RefreshToken, Path: refreshCookiePath,
		Expires: tokens.RefreshExpiresAt, HttpOnly: true,
	})
	writeSessionCookie(w, cfg, http.Cookie{
		Name: middleware.CSRFCookieName, Value: rand.Text(), Path: "/",
		Expires: tokens.RefreshExpiresAt,
	})
}

func clearSessionCookies(w http.ResponseWriter, cfg CookieConfig) {
	expired := time.Unix(1, 0)

	writeSessionCookie(w, cfg, http.Cookie{
		Name: middleware.AccessCookieName, Path: "/", Expires: expired, MaxAge: -1, HttpOnly: true,
	})
	writeSessionCookie(w, cfg, http.Cookie{
		Name: refreshCookieName, Path: refreshCookiePath, Expires: expired, MaxAge: -1, HttpOnly: true,
	})
	writeSessionCookie(w, cfg, http.Cookie{
		Name: middleware.CSRFCookieName, Path: "/", Expires: expired, MaxAge: -1,
	})
}

func writeSessionCookie(w http.ResponseWriter, cfg CookieConfig, cookie http.Cookie) {
	cookie.Secure = cfg.Secure
	cookie.SameSite = http.SameSiteLaxMode

	http.SetCookie(w, &cookie)
}

func readRefreshCookie(r *http.Request) string {
	cookie, err := r.Cookie(refreshCookieName)
	if err != nil {
		return ""
	}

	return cookie.Value
}
