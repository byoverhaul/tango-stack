package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCSRFProtect(t *testing.T) {
	tests := []struct {
		name   string
		method string
		cookie string
		header string
		want   int
	}{
		{"safe method skips", http.MethodGet, "", "", http.StatusOK},
		{"matching double submit", http.MethodPost, "abc", "abc", http.StatusOK},
		{"missing header", http.MethodPost, "abc", "", http.StatusForbidden},
		{"missing cookie", http.MethodPost, "", "abc", http.StatusForbidden},
		{"mismatch", http.MethodPost, "abc", "xyz", http.StatusForbidden},
	}

	handler := CSRFProtect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "/", nil)
			if test.cookie != "" {
				request.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: test.cookie})
			}

			if test.header != "" {
				request.Header.Set(CSRFHeaderName, test.header)
			}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}
		})
	}
}
