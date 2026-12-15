package http

import (
	"context"
	"net/http"
	"strings"
)

type contextKey string

const (
	userIDContextKey     contextKey = "userID"
	cookieAuthContextKey contextKey = "cookieAuth"
)

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.tokenManager == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "authentication service unavailable",
			})
			return
		}

		authHeader := r.Header.Get("Authorization")
		parts := strings.Fields(authHeader)
		cookieAuth := false
		var rawToken string
		if authHeader != "" {
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing or invalid authorization header"})
				return
			}
			rawToken = parts[1]
		} else if s.cookieSessions != nil {
			cookie, err := r.Cookie(s.cookies().access)
			if err == nil {
				rawToken = cookie.Value
				cookieAuth = true
			}
		}
		if rawToken == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing or invalid authorization header"})
			return
		}

		userID, err := s.tokenManager.Validate(rawToken)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "invalid or expired access token",
			})
			return
		}
		if cookieAuth && unsafeMethod(r.Method) && !s.validateCSRFRequest(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "missing or invalid CSRF token"})
			return
		}

		ctx := context.WithValue(r.Context(), userIDContextKey, userID)
		ctx = context.WithValue(ctx, cookieAuthContextKey, cookieAuth)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
