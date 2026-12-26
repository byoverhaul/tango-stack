package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"__TANGO_MODULE__/internal/adapter/http/middleware"
	appauth "__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/user"
)

const maxJSONBodyBytes = 64 * 1024

var errUnsupportedMediaType = errors.New("unsupported media type")

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errUnsupportedMediaType
	}

	body := http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("unexpected trailing JSON content")
	}

	return nil
}

func writeBindError(w http.ResponseWriter, err error) {
	var maxBytesErr *http.MaxBytesError

	switch {
	case errors.Is(err, errUnsupportedMediaType):
		writeError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
	case errors.As(err, &maxBytesErr):
		writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
	default:
		writeError(w, http.StatusBadRequest, "invalid request body")
	}
}

func MapDomainError(err error) (int, string) {
	switch {
	case errors.Is(err, user.ErrInvalidInput), errors.Is(err, user.ErrInvalidRole):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, user.ErrInvalidPassword), errors.Is(err, appauth.ErrUnauthorized):
		return http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, user.ErrForbidden):
		return http.StatusForbidden, "forbidden"
	case errors.Is(err, appauth.ErrVerificationRate):
		return http.StatusTooManyRequests, "verification requested too recently"
	case errors.Is(err, user.ErrNotFound):
		return http.StatusNotFound, "user not found"
	case errors.Is(err, user.ErrDuplicateEmail), errors.Is(err, user.ErrDuplicateUsername), errors.Is(err, user.ErrLastAdmin):
		return http.StatusConflict, err.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable, "service unavailable"
	default:
		return http.StatusInternalServerError, "internal server error"
	}
}

func writeDomainError(w http.ResponseWriter, err error) {
	status, message := MapDomainError(err)
	writeError(w, status, message)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func currentUser(r *http.Request) (*user.User, bool) {
	return middleware.UserFromContext(r.Context())
}
