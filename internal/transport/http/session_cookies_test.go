package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	featureauth "github.com/bidmybl/collab-space/internal/features/auth"
	"github.com/bidmybl/collab-space/internal/features/users"
	platformcsrf "github.com/bidmybl/collab-space/internal/platform/csrf"
)

func TestCookieLoginAndCSRFProtection(t *testing.T) {
	csrfManager, err := platformcsrf.NewManager("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	server := newServer(":0", fakeDatabase{}, fakeRedis{}, fakeUserAuthenticator{
		loginFunc: func(context.Context, string, string) (users.User, error) {
			return users.User{ID: "user-1", Email: "alice@example.com"}, nil
		},
	}, fakeTokenManager{
		validateFunc: func(token string) (string, error) {
			if token != "access-secret" {
				return "", users.ErrNotFound
			}
			return "user-1", nil
		},
	})
	server.csrfManager = csrfManager
	server.cookieSessions = &CookieSessionOptions{Secure: true, AccessTokenTTL: time.Minute, RefreshTokenTTL: time.Hour}
	server.authService = fakeAuthenticator{
		issueFunc: func(context.Context, string) (featureauth.TokenPair, error) {
			return featureauth.TokenPair{AccessToken: "access-secret", RefreshToken: "refresh-secret", TokenType: "Bearer"}, nil
		},
	}

	csrfResponse := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(csrfResponse, httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil))
	if csrfResponse.Code != http.StatusOK {
		t.Fatalf("CSRF endpoint status = %d, want %d", csrfResponse.Code, http.StatusOK)
	}
	initialCookies := csrfResponse.Result().Cookies()
	initialToken := cookieValue(t, initialCookies, "__Host-csrf_token")

	loginRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"alice@example.com","password":"secret"}`))
	loginRequest.Header.Set(authModeHeader, "cookie")
	loginRequest.Header.Set(csrfHeader, initialToken)
	for _, cookie := range initialCookies {
		loginRequest.AddCookie(cookie)
	}
	loginResponse := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("cookie login status = %d, want %d; body = %s", loginResponse.Code, http.StatusOK, loginResponse.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if body["csrf_token"] == "" || body["access_token"] != "" || body["refresh_token"] != "" {
		t.Fatalf("cookie login response exposed tokens or omitted CSRF token: %v", body)
	}
	sessionCookies := loginResponse.Result().Cookies()
	if cookieValue(t, sessionCookies, "__Host-cs_access") != "access-secret" || cookieValue(t, sessionCookies, "__Host-cs_refresh") != "refresh-secret" {
		t.Fatal("login did not set access and refresh cookies")
	}
	for _, cookie := range sessionCookies {
		if !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
			t.Errorf("cookie %q missing Secure or SameSite=Lax: %+v", cookie.Name, cookie)
		}
		if (cookie.Name == "__Host-cs_access" || cookie.Name == "__Host-cs_refresh" || cookie.Name == "__Host-csrf_context") && !cookie.HttpOnly {
			t.Errorf("cookie %q must be HttpOnly", cookie.Name)
		}
	}

	protected := server.authenticate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	missingCSRF := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", nil)
	for _, cookie := range sessionCookies {
		missingCSRF.AddCookie(cookie)
	}
	missingResponse := httptest.NewRecorder()
	protected.ServeHTTP(missingResponse, missingCSRF)
	if missingResponse.Code != http.StatusForbidden {
		t.Fatalf("POST without CSRF status = %d, want %d", missingResponse.Code, http.StatusForbidden)
	}

	validRequest := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", nil)
	for _, cookie := range sessionCookies {
		validRequest.AddCookie(cookie)
		if cookie.Name == "__Host-csrf_token" {
			validRequest.Header.Set(csrfHeader, cookie.Value)
		}
	}
	validResponse := httptest.NewRecorder()
	protected.ServeHTTP(validResponse, validRequest)
	if validResponse.Code != http.StatusNoContent {
		t.Fatalf("POST with CSRF status = %d, want %d; body = %s", validResponse.Code, http.StatusNoContent, validResponse.Body.String())
	}
}

func cookieValue(t *testing.T, cookies []*http.Cookie, name string) string {
	t.Helper()
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie.Value
		}
	}
	t.Fatalf("cookie %q not found", name)
	return ""
}
