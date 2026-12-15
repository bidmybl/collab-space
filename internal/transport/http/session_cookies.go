package http

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	authModeHeader = "X-Auth-Mode"
	csrfHeader     = "X-CSRF-Token"
)

type cookieNames struct {
	access  string
	refresh string
	context string
	token   string
}

func (s *Server) cookies() cookieNames {
	if s.cookieSessions != nil && s.cookieSessions.Secure {
		return cookieNames{
			access:  "__Host-cs_access",
			refresh: "__Host-cs_refresh",
			context: "__Host-csrf_context",
			token:   "__Host-csrf_token",
		}
	}
	return cookieNames{access: "cs_access", refresh: "cs_refresh", context: "csrf_context", token: "csrf_token"}
}

func (s *Server) cookieModeRequested(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get(authModeHeader)), "cookie")
}

func (s *Server) rejectUnsupportedAuthMode(w http.ResponseWriter, r *http.Request) bool {
	mode := strings.TrimSpace(r.Header.Get(authModeHeader))
	if mode == "" || strings.EqualFold(mode, "cookie") {
		return false
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported authentication mode"})
	return true
}

func (s *Server) issueCSRFToken(w http.ResponseWriter, r *http.Request) {
	if s.cookieSessions == nil || s.csrfManager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "cookie sessions are unavailable"})
		return
	}
	contextID, err := s.csrfManager.NewContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to create CSRF token"})
		return
	}
	token, err := s.csrfManager.Generate(contextID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to create CSRF token"})
		return
	}
	s.setCSRFContextCookies(w, contextID, token)
	writeJSON(w, http.StatusOK, map[string]string{"csrf_token": token})
}

func (s *Server) newCSRFContext(w http.ResponseWriter) (string, string, error) {
	contextID, err := s.csrfManager.NewContext()
	if err != nil {
		return "", "", err
	}
	token, err := s.csrfManager.Generate(contextID)
	if err != nil {
		return "", "", err
	}
	s.setCSRFContextCookies(w, contextID, token)
	return contextID, token, nil
}

func (s *Server) setSessionCookies(w http.ResponseWriter, access, refresh string) (string, error) {
	if s.cookieSessions == nil || s.csrfManager == nil {
		return "", errors.New("cookie sessions are unavailable")
	}
	names := s.cookies()
	set := func(name, value string, ttl time.Duration, httpOnly bool) {
		cookie := &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: httpOnly, Secure: s.cookieSessions.Secure, SameSite: http.SameSiteLaxMode}
		if ttl > 0 {
			cookie.MaxAge = int(ttl.Seconds())
			cookie.Expires = time.Now().Add(ttl)
		}
		http.SetCookie(w, cookie)
	}
	set(names.access, access, s.cookieSessions.AccessTokenTTL, true)
	set(names.refresh, refresh, s.cookieSessions.RefreshTokenTTL, true)
	_, token, err := s.newCSRFContext(w)
	return token, err
}

func (s *Server) setCSRFContextCookies(w http.ResponseWriter, contextID, token string) {
	names := s.cookies()
	for _, item := range []struct {
		name     string
		value    string
		httpOnly bool
	}{{names.context, contextID, true}, {names.token, token, false}} {
		http.SetCookie(w, &http.Cookie{Name: item.name, Value: item.value, Path: "/", HttpOnly: item.httpOnly, Secure: s.cookieSessions.Secure, SameSite: http.SameSiteLaxMode, MaxAge: int(s.cookieSessions.RefreshTokenTTL.Seconds()), Expires: time.Now().Add(s.cookieSessions.RefreshTokenTTL)})
	}
}

func (s *Server) clearSessionCookies(w http.ResponseWriter) {
	names := s.cookies()
	for _, name := range []string{names.access, names.refresh, names.context, names.token} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", HttpOnly: name != names.token, Secure: s.cookieSessions != nil && s.cookieSessions.Secure, SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(1, 0)})
	}
}

func (s *Server) validateCSRFRequest(r *http.Request) bool {
	if s.csrfManager == nil || s.cookieSessions == nil {
		return false
	}
	names := s.cookies()
	contextCookie, err := r.Cookie(names.context)
	if err != nil || contextCookie.Value == "" {
		return false
	}
	cookieToken, err := r.Cookie(names.token)
	if err != nil || cookieToken.Value == "" {
		return false
	}
	headerToken := r.Header.Get(csrfHeader)
	if headerToken == "" || subtle.ConstantTimeCompare([]byte(headerToken), []byte(cookieToken.Value)) != 1 {
		return false
	}
	return s.csrfManager.Validate(headerToken, contextCookie.Value)
}

func unsafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}
