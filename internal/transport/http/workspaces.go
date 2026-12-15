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

type updateWorkspaceRequest struct {
	Name string `json:"name"`
}

type createWorkspaceInvitationRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type acceptWorkspaceInvitationRequest struct {
	Token string `json:"token"`
}

type updateWorkspaceMemberRoleRequest struct {
	Role string `json:"role"`
}

type workspaceInvitationResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type workspaceResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type workspaceMemberResponse struct {
	UserID      string    `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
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

	writeJSON(w, nethttp.StatusCreated, toWorkspaceResponse(workspace))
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
		response = append(response, toWorkspaceResponse(workspace))
	}

	writeJSON(w, nethttp.StatusOK, response)
}

func (s *Server) getWorkspace(w nethttp.ResponseWriter, r *nethttp.Request) {
	requesterID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || requesterID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	service, ok := s.workspaceService.(workspaceCRUDService)
	if !ok || service == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "workspace service unavailable"})
		return
	}

	workspace, err := service.Get(r.Context(), r.PathValue("workspaceID"), requesterID)
	if err != nil {
		writeWorkspaceError(w, err, "get workspace")
		return
	}
	writeJSON(w, nethttp.StatusOK, toWorkspaceResponse(workspace))
}

func (s *Server) updateWorkspace(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req updateWorkspaceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	requesterID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || requesterID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	service, ok := s.workspaceService.(workspaceCRUDService)
	if !ok || service == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "workspace service unavailable"})
		return
	}

	workspace, err := service.Update(r.Context(), r.PathValue("workspaceID"), req.Name, requesterID)
	if err != nil {
		writeWorkspaceError(w, err, "update workspace")
		return
	}
	writeJSON(w, nethttp.StatusOK, toWorkspaceResponse(workspace))
}

func (s *Server) deleteWorkspace(w nethttp.ResponseWriter, r *nethttp.Request) {
	requesterID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || requesterID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	service, ok := s.workspaceService.(workspaceCRUDService)
	if !ok || service == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "workspace service unavailable"})
		return
	}

	if err := service.Delete(r.Context(), r.PathValue("workspaceID"), requesterID); err != nil {
		writeWorkspaceError(w, err, "delete workspace")
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func toWorkspaceResponse(workspace workspaces.Workspace) workspaceResponse {
	return workspaceResponse{
		ID: workspace.ID, Name: workspace.Name, CreatedBy: workspace.CreatedBy,
		CreatedAt: workspace.CreatedAt, UpdatedAt: workspace.UpdatedAt,
	}
}

func writeWorkspaceError(w nethttp.ResponseWriter, err error, operation string) {
	switch {
	case errors.Is(err, workspaces.ErrInvalidWorkspaceID), errors.Is(err, workspaces.ErrInvalidName):
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, workspaces.ErrInvalidUserID):
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
	case errors.Is(err, workspaces.ErrNotFound):
		writeJSON(w, nethttp.StatusNotFound, map[string]string{"error": "workspace not found"})
	case errors.Is(err, workspaces.ErrForbidden):
		writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": "insufficient permissions"})
	default:
		slog.Error(operation, "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "internal server error"})
	}
}

func (s *Server) listWorkspaceMembers(
	w nethttp.ResponseWriter,
	r *nethttp.Request,
) {
	if s.workspaceService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"error": "workspace service unavailable",
		})
		return
	}

	requesterID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || requesterID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
			"error": "unauthorized",
		})
		return
	}

	workspaceID := r.PathValue("workspaceID")

	members, err := s.workspaceService.ListMembers(
		r.Context(),
		workspaceID,
		requesterID,
	)
	if err != nil {
		switch {
		case errors.Is(err, workspaces.ErrInvalidWorkspaceID):
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{
				"error": err.Error(),
			})
		case errors.Is(err, workspaces.ErrInvalidUserID):
			writeJSON(w, nethttp.StatusUnauthorized, map[string]string{
				"error": "unauthorized",
			})
		case errors.Is(err, workspaces.ErrForbidden):
			writeJSON(w, nethttp.StatusForbidden, map[string]string{
				"error": "insufficient permissions",
			})
		default:
			slog.Error("failed to list workspace members", "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{
				"error": "internal server error",
			})
		}
		return
	}

	response := make([]workspaceMemberResponse, 0, len(members))
	for _, member := range members {
		response = append(response, workspaceMemberResponse{
			UserID:      member.UserID,
			DisplayName: member.DisplayName,
			Role:        string(member.Role),
			JoinedAt:    member.JoinedAt,
		})
	}

	writeJSON(w, nethttp.StatusOK, response)
}

func (s *Server) createWorkspaceInvitation(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req createWorkspaceInvitationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if s.workspaceService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "workspace service unavailable"})
		return
	}
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	created, err := s.workspaceService.CreateInvitation(r.Context(), r.PathValue("workspaceID"), req.Email, userID, workspaces.Role(req.Role))
	if err != nil {
		switch {
		case errors.Is(err, workspaces.ErrInvalidWorkspaceID), errors.Is(err, workspaces.ErrInvalidEmail), errors.Is(err, workspaces.ErrInvalidRole):
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, workspaces.ErrForbidden):
			writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": err.Error()})
		case errors.Is(err, workspaces.ErrAlreadyMember), errors.Is(err, workspaces.ErrInvitationExists):
			writeJSON(w, nethttp.StatusConflict, map[string]string{"error": err.Error()})
		default:
			slog.Error("failed to create workspace invitation", "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "internal server error"})
		}
		return
	}
	writeJSON(w, nethttp.StatusCreated, workspaceInvitationResponse{
		ID: created.Invitation.ID, Email: created.Invitation.Email,
		Role: string(created.Invitation.Role), Token: created.Token,
		ExpiresAt: created.Invitation.ExpiresAt, CreatedAt: created.Invitation.CreatedAt,
	})
}

func (s *Server) acceptWorkspaceInvitation(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req acceptWorkspaceInvitationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.workspaceService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "workspace service unavailable"})
		return
	}
	if err := s.workspaceService.AcceptInvitation(r.Context(), req.Token, userID); err != nil {
		if errors.Is(err, workspaces.ErrInvalidUserID) {
			writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		} else if errors.Is(err, workspaces.ErrInvitationNotFound) {
			writeJSON(w, nethttp.StatusNotFound, map[string]string{"error": err.Error()})
		} else if errors.Is(err, workspaces.ErrAlreadyMember) {
			writeJSON(w, nethttp.StatusConflict, map[string]string{"error": err.Error()})
		} else {
			slog.Error("failed to accept workspace invitation", "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "internal server error"})
		}
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (s *Server) revokeWorkspaceInvitation(w nethttp.ResponseWriter, r *nethttp.Request) {
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.workspaceService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "workspace service unavailable"})
		return
	}
	err := s.workspaceService.RevokeInvitation(r.Context(), r.PathValue("workspaceID"), r.PathValue("invitationID"), userID)
	if err != nil {
		if errors.Is(err, workspaces.ErrInvalidWorkspaceID) {
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": err.Error()})
		} else if errors.Is(err, workspaces.ErrInvitationNotFound) {
			writeJSON(w, nethttp.StatusNotFound, map[string]string{"error": err.Error()})
		} else {
			slog.Error("failed to revoke workspace invitation", "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "internal server error"})
		}
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (s *Server) updateWorkspaceMemberRole(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req updateWorkspaceMemberRoleRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	requesterID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || requesterID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.workspaceService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "workspace service unavailable"})
		return
	}
	err := s.workspaceService.UpdateMemberRole(r.Context(), r.PathValue("workspaceID"), r.PathValue("userID"), requesterID, workspaces.Role(req.Role))
	if err != nil {
		switch {
		case errors.Is(err, workspaces.ErrInvalidWorkspaceID), errors.Is(err, workspaces.ErrInvalidRole):
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, workspaces.ErrInvalidUserID):
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, workspaces.ErrForbidden):
			writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": "insufficient permissions"})
		default:
			slog.Error("failed to update workspace member role", "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "internal server error"})
		}
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (s *Server) removeWorkspaceMember(w nethttp.ResponseWriter, r *nethttp.Request) {
	requesterID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || requesterID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.workspaceService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "workspace service unavailable"})
		return
	}
	err := s.workspaceService.RemoveMember(r.Context(), r.PathValue("workspaceID"), r.PathValue("userID"), requesterID)
	if err != nil {
		switch {
		case errors.Is(err, workspaces.ErrInvalidWorkspaceID):
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, workspaces.ErrInvalidUserID):
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, workspaces.ErrForbidden):
			writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": "insufficient permissions"})
		default:
			slog.Error("failed to remove workspace member", "error", err)
			writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "internal server error"})
		}
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}
