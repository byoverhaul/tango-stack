package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORS(t *testing.T) {
	const frontend = "https://app.example.com"

	handler := CORS(frontend)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	tests := []struct {
		name       string
		method     string
		origin     string
		preflight  bool
		wantStatus int
		wantOrigin string
		wantMethod bool
	}{
		{"frontend request", http.MethodPost, frontend, false, http.StatusTeapot, frontend, false},
		{"frontend preflight", http.MethodOptions, frontend, true, http.StatusNoContent, frontend, true},
		{"foreign request", http.MethodPost, "https://evil.example.com", false, http.StatusTeapot, "", false},
		{"foreign preflight", http.MethodOptions, "https://evil.example.com", true, http.StatusNoContent, "", false},
		{"same-origin request", http.MethodGet, "", false, http.StatusTeapot, "", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "/api/auth/me", nil)
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}

			if test.preflight {
				request.Header.Set("Access-Control-Request-Method", http.MethodPatch)
			}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			header := recorder.Header()
			if recorder.Code != test.wantStatus || header.Get("Access-Control-Allow-Origin") != test.wantOrigin {
				t.Fatalf("status = %d, headers = %v", recorder.Code, header)
			}

			if got := header.Get("Access-Control-Allow-Methods") != ""; got != test.wantMethod {
				t.Fatalf("allows methods = %t, want %t", got, test.wantMethod)
			}
		})
	}
}
