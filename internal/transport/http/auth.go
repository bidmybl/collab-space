package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"time"

	featureauth "github.com/bidmybl/collab-space/internal/features/auth"
	"github.com/bidmybl/collab-space/internal/features/users"
)

type userAuthenticator interface {
	Register(
		ctx context.Context,
		email string,
		password string,
		displayName string,
	) (users.User, error)

	Login(
		ctx context.Context,
		email string,
		password string,
	) (users.User, error)

	GetByID(ctx context.Context, id string) (users.User, error)
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type userResponse struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type loginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
}

func decodeJSON(w nethttp.ResponseWriter, r *nethttp.Request, dst any) bool {
	r.Body = nethttp.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{
			"error": "invalid request body",
		})
		return false
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{
			"error": "request must contain a single JSON object",
		})
		return false
	}

	return true
}

func (s *Server) register(w nethttp.ResponseWriter, r *nethttp.Request) {
	if s.rejectUnsupportedAuthMode(w, r) {
		return
	}
	if s.cookieModeRequested(r) && !s.validateCSRFRequest(r) {
		writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": "missing or invalid CSRF token"})
		return
	}
	var req registerRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if s.userService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "user service unavailable",
		})
		return
	}

	user, err := s.userService.Register(
		r.Context(),
		req.Email,
		req.Password,
		req.DisplayName,
	)
	if err != nil {
		switch {
		case errors.Is(err, users.ErrInvalidEmail),
			errors.Is(err, users.ErrInvalidPassword),
			errors.Is(err, users.ErrInvalidDisplayName):
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{
				"error": err.Error(),
			})

		case errors.Is(err, users.ErrEmailAlreadyExists):
			writeJSON(w, nethttp.StatusConflict, map[string]string{
				"error": "email already exists",
			})

		default:
			slog.Error("failed to register user", "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
				"error": "internal server error",
			})
		}
		return
	}

	writeJSON(w, nethttp.StatusCreated, userResponse{
		ID:          user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
	})
}

func (s *Server) login(w nethttp.ResponseWriter, r *nethttp.Request) {
	if s.rejectUnsupportedAuthMode(w, r) {
		return
	}
	cookieMode := s.cookieModeRequested(r)
	if cookieMode && (s.cookieSessions == nil || s.csrfManager == nil) {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "cookie sessions are unavailable"})
		return
	}
	if cookieMode && !s.validateCSRFRequest(r) {
		writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": "missing or invalid CSRF token"})
		return
	}
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if s.userService == nil || s.authService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "authentication service unavailable",
		})
		return
	}

	user, err := s.userService.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, users.ErrInvalidCredentials) {
			writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
				"error": "invalid email or password",
			})
			return
		}

		slog.Error("failed to authenticate user", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
			"error": "internal server error",
		})
		return
	}

	pair, err := s.authService.Issue(r.Context(), user.ID)
	if err != nil {
		slog.Error("failed to issue token pair", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
			"error": "internal server error",
		})
		return
	}

	if cookieMode {
		csrfToken, err := s.setSessionCookies(w, pair.AccessToken, pair.RefreshToken)
		if err != nil {
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "unable to create browser session"})
			return
		}
		writeJSON(w, nethttp.StatusOK, map[string]string{"csrf_token": csrfToken})
		return
	}
	writeJSON(w, nethttp.StatusOK, pair)
}

func (s *Server) refresh(w nethttp.ResponseWriter, r *nethttp.Request) {
	if s.rejectUnsupportedAuthMode(w, r) {
		return
	}
	names := s.cookies()
	refreshCookie, cookieErr := r.Cookie(names.refresh)
	cookieMode := s.cookieSessions != nil && cookieErr == nil
	refreshToken := ""
	if cookieMode {
		if !s.validateCSRFRequest(r) {
			writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": "missing or invalid CSRF token"})
			return
		}
		refreshToken = refreshCookie.Value
	} else {
		var req refreshRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		refreshToken = req.RefreshToken
	}

	if s.authService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "authentication service unavailable",
		})
		return
	}

	pair, err := s.authService.Refresh(r.Context(), refreshToken)
	if err != nil {
		if errors.Is(err, featureauth.ErrInvalidRefreshToken) {
			if cookieMode {
				s.clearSessionCookies(w)
			}
			writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
				"error": "invalid refresh token",
			})
			return
		}

		if errors.Is(err, featureauth.ErrRefreshTokenReuse) {
			slog.Warn("refresh token reuse detected")
			if cookieMode {
				s.clearSessionCookies(w)
			}
			writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
				"error": "refresh token reuse detected; session revoked",
			})
			return
		}

		slog.Error("failed to refresh token", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
			"error": "internal server error",
		})
		return
	}

	if cookieMode {
		csrfToken, err := s.setSessionCookies(w, pair.AccessToken, pair.RefreshToken)
		if err != nil {
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "unable to rotate browser session"})
			return
		}
		writeJSON(w, nethttp.StatusOK, map[string]string{"csrf_token": csrfToken})
		return
	}
	writeJSON(w, nethttp.StatusOK, pair)
}

func (s *Server) logout(w nethttp.ResponseWriter, r *nethttp.Request) {
	if s.rejectUnsupportedAuthMode(w, r) {
		return
	}
	names := s.cookies()
	refreshCookie, cookieErr := r.Cookie(names.refresh)
	cookieMode := s.cookieSessions != nil && cookieErr == nil
	refreshToken := ""
	if cookieMode {
		if !s.validateCSRFRequest(r) {
			writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": "missing or invalid CSRF token"})
			return
		}
		refreshToken = refreshCookie.Value
	} else {
		var req logoutRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		refreshToken = req.RefreshToken
	}

	if s.authService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "authentication service unavailable",
		})
		return
	}

	if err := s.authService.Revoke(r.Context(), refreshToken); err != nil {
		if errors.Is(err, featureauth.ErrInvalidRefreshToken) {
			if cookieMode {
				s.clearSessionCookies(w)
			}
			writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
				"error": "invalid refresh token",
			})
			return
		}

		slog.Error("failed to revoke refresh token", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
			"error": "internal server error",
		})
		return
	}
	if cookieMode {
		s.clearSessionCookies(w)
	}

	writeJSON(w, nethttp.StatusOK, map[string]string{
		"status": "logged out",
	})
}

func (s *Server) currentUser(
	w nethttp.ResponseWriter,
	r *nethttp.Request,
) {
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
			"error": "unauthorized",
		})
		return
	}

	if s.userService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "user service unavailable",
		})
		return
	}

	user, err := s.userService.GetByID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, users.ErrNotFound) {
			writeJSON(w, nethttp.StatusNotFound, map[string]string{
				"error": "user not found",
			})
			return
		}

		slog.Error("failed to get current user", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
			"error": "internal server error",
		})
		return
	}

	writeJSON(w, nethttp.StatusOK, userResponse{
		ID:          user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
	})
}
