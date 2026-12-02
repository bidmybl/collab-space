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

type userRegistrar interface {
	Register(
		ctx context.Context,
		email string,
		password string,
		displayName string,
	) (users.User, error)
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

	// Запрещаем несколько JSON-объектов в одном запросе.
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
