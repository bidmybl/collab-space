package http

import (
	"errors"
	"log/slog"
	nethttp "net/http"
	"time"

	"github.com/bidmybl/collab-space/internal/features/workspaces"
)

type createWorkspaceRequest struct {
	Name string `json:"name"`
}

type workspaceResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Server) createWorkspace(
	w nethttp.ResponseWriter,
	r *nethttp.Request,
) {
	var req createWorkspaceRequest

	if !decodeJSON(w, r, &req) {
		return
	}

	if s.workspaceService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "workspace service unavailable",
		})
		return
	}

	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
			"error": "unauthorized",
		})
		return
	}

	workspace, err := s.workspaceService.Create(
		r.Context(),
		req.Name,
		userID,
	)
	if err != nil {
		if errors.Is(err, workspaces.ErrInvalidName) {
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{
				"error": err.Error(),
			})
			return
		}

		slog.Error("failed to create workspace", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
			"error": "internal server error",
		})
		return
	}

	writeJSON(w, nethttp.StatusCreated, workspaceResponse{
		ID:        workspace.ID,
		Name:      workspace.Name,
		CreatedBy: workspace.CreatedBy,
		CreatedAt: workspace.CreatedAt,
		UpdatedAt: workspace.UpdatedAt,
	})
}
func (s *Server) listWorkspaces(
	w nethttp.ResponseWriter,
	r *nethttp.Request,
) {
	if s.workspaceService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "workspace service unavailable",
		})
		return
	}

	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
			"error": "unauthorized",
		})
		return
	}

	workspaces, err := s.workspaceService.ListByUser(r.Context(), userID)
	if err != nil {
		slog.Error("failed to list workspaces", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
			"error": "internal server error",
		})
		return
	}

	response := make([]workspaceResponse, 0, len(workspaces))
	for _, workspace := range workspaces {
		response = append(response, workspaceResponse{
			ID:        workspace.ID,
			Name:      workspace.Name,
			CreatedBy: workspace.CreatedBy,
			CreatedAt: workspace.CreatedAt,
			UpdatedAt: workspace.UpdatedAt,
		})
	}

	writeJSON(w, nethttp.StatusOK, response)
}
