package jwt

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"__TANGO_MODULE__/internal/auth"
)

const (
	testAccessSecret  = "test-access-secret-that-is-at-least-32-bytes"
	testRefreshSecret = "test-refresh-secret-that-is-at-least-32-bytes"
)

func newTestService(t *testing.T, issuer string) *Service {
	t.Helper()

	service, err := NewService(testAccessSecret, testRefreshSecret, 15, 168, issuer, "audience")
	if err != nil {
		t.Fatal(err)
	}

	return service
}

func TestServiceTokenTypesVersionsAndValidation(t *testing.T) {
	service := newTestService(t, "issuer")

	access, _, err := service.GenerateAccessToken(42, 3)
	if err != nil {
		t.Fatal(err)
	}

	refresh, _, err := service.GenerateRefreshToken(42, 3)
	if err != nil {
		t.Fatal(err)
	}

	claims, err := service.ValidateRefreshToken(refresh)
	if err != nil {
		t.Fatal(err)
	}

	if claims.UserID != 42 || claims.TokenVersion != 3 {
		t.Fatalf("claims = %+v", claims)
	}

	if _, err := service.ValidateRefreshToken(access); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("access token as refresh token error = %v", err)
	}
}

func TestServiceRejectsDifferentIssuerAndAudience(t *testing.T) {
	issuerA := newTestService(t, "issuer-a")
	issuerB := newTestService(t, "issuer-b")

	token, _, err := issuerA.GenerateAccessToken(1, 1)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := issuerB.ValidateAccessToken(token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("error = %v", err)
	}
}

func TestNewServiceRejectsWeakSecrets(t *testing.T) {
	tests := []struct {
		name    string
		access  string
		refresh string
	}{
		{"empty", "", ""},
		{"short access", "short", testRefreshSecret},
		{"short refresh", testAccessSecret, "short"},
		{"blank padded", strings.Repeat(" ", 40), testRefreshSecret},
		{"identical", testAccessSecret, testAccessSecret},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, err := NewService(test.access, test.refresh, 15, 168, "issuer", "audience")
			if !errors.Is(err, ErrWeakSecret) || service != nil {
				t.Fatalf("service = %v, error = %v, want ErrWeakSecret", service, err)
			}

			if test.access != "" && strings.Contains(err.Error(), test.access) {
				t.Fatal("error exposed a secret value")
			}
		})
	}
}

func TestServiceRejectsTokenSignedWithEmptyKey(t *testing.T) {
	service := newTestService(t, "issuer")

	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(
		`{"iss":"issuer","aud":"audience","sub":1,"ver":1,"jti":"forged","typ":"access","exp":4102444800,"iat":1700000000}`,
	))
	mac := hmac.New(sha256.New, nil)
	_, _ = mac.Write([]byte(header + "." + payload))
	forged := header + "." + payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	if _, err := service.ValidateAccessToken(forged); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("error = %v, want ErrInvalidToken", err)
	}
}
