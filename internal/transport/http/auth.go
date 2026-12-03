package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"time"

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

type loginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

func (s *Server) register(w nethttp.ResponseWriter, r *nethttp.Request) {
	r.Body = nethttp.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req registerRequest
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{
			"error": "invalid request body",
		})
		return
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{
			"error": "request must contain a single JSON object",
		})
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

	response := userResponse{
		ID:          user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
	}

	writeJSON(w, nethttp.StatusCreated, response)
}

func (s *Server) login(w nethttp.ResponseWriter, r *nethttp.Request) {
	r.Body = nethttp.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req loginRequest
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{
			"error": "invalid request body",
		})
		return
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{
			"error": "request must contain a single JSON object",
		})
		return
	}

	if s.userService == nil || s.tokenManager == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "authentication service unavailable",
		})
		return
	}

	user, err := s.userService.Login(
		r.Context(),
		req.Email,
		req.Password,
	)
	if err != nil {
		switch {
		case errors.Is(err, users.ErrInvalidCredentials):
			writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
				"error": "invalid email or password",
			})

		default:
			slog.Error("failed to authenticate user", "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
				"error": "internal server error",
			})
		}
		return
	}

	accessToken, err := s.tokenManager.Generate(user.ID)
	if err != nil {
		slog.Error("failed to generate access token", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
			"error": "internal server error",
		})
		return
	}

	writeJSON(w, nethttp.StatusOK, loginResponse{
		AccessToken: accessToken,
		TokenType:   "Bearer",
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
