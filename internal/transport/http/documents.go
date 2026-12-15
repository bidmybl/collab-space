package http

import (
	"errors"
	"log/slog"
	nethttp "net/http"
	"strconv"
	"time"

	"github.com/bidmybl/collab-space/internal/features/documents"
)

type documentRequest struct {
	Title           string `json:"title"`
	Content         string `json:"content"`
	ExpectedVersion int    `json:"expected_version"`
}

type documentResponse struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Title       string    `json:"title"`
	Content     string    `json:"content"`
	Version     int       `json:"version"`
	CreatedBy   *string   `json:"created_by"`
	UpdatedBy   *string   `json:"updated_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toDocumentResponse(doc documents.Document) documentResponse {
	return documentResponse{doc.ID, doc.WorkspaceID, doc.Title, doc.Content, doc.Version, doc.CreatedBy, doc.UpdatedBy, doc.CreatedAt, doc.UpdatedAt}
}

func (s *Server) createDocument(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req documentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.documentService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "document service unavailable"})
		return
	}
	doc, err := s.documentService.Create(r.Context(), r.PathValue("workspaceID"), userID, req.Title, req.Content)
	if err != nil {
		s.writeDocumentError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusCreated, toDocumentResponse(doc))
}

func (s *Server) listDocuments(w nethttp.ResponseWriter, r *nethttp.Request) {
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.documentService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "document service unavailable"})
		return
	}
	docs, err := s.documentService.ListByWorkspace(r.Context(), r.PathValue("workspaceID"), userID)
	if err != nil {
		s.writeDocumentError(w, err)
		return
	}
	response := make([]documentResponse, 0, len(docs))
	for _, doc := range docs {
		response = append(response, toDocumentResponse(doc))
	}
	writeJSON(w, nethttp.StatusOK, response)
}

func (s *Server) getDocument(w nethttp.ResponseWriter, r *nethttp.Request) {
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.documentService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "document service unavailable"})
		return
	}
	doc, err := s.documentService.Get(r.Context(), r.PathValue("workspaceID"), r.PathValue("documentID"), userID)
	if err != nil {
		s.writeDocumentError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toDocumentResponse(doc))
}

func (s *Server) updateDocument(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req documentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.documentService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "document service unavailable"})
		return
	}
	doc, err := s.documentService.Update(r.Context(), r.PathValue("workspaceID"), r.PathValue("documentID"), userID, req.Title, req.Content, req.ExpectedVersion)
	if err != nil {
		s.writeDocumentError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toDocumentResponse(doc))
}

func (s *Server) deleteDocument(w nethttp.ResponseWriter, r *nethttp.Request) {
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.documentService == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "document service unavailable"})
		return
	}
	version, err := strconv.Atoi(r.URL.Query().Get("expected_version"))
	if err != nil {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": documents.ErrInvalidVersion.Error()})
		return
	}
	if err := s.documentService.Delete(r.Context(), r.PathValue("workspaceID"), r.PathValue("documentID"), userID, version); err != nil {
		s.writeDocumentError(w, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (s *Server) writeDocumentError(w nethttp.ResponseWriter, err error) {
	switch {
	case errors.Is(err, documents.ErrInvalidID), errors.Is(err, documents.ErrInvalidInput), errors.Is(err, documents.ErrInvalidVersion):
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, documents.ErrForbidden):
		writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": err.Error()})
	case errors.Is(err, documents.ErrNotFound):
		writeJSON(w, nethttp.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, documents.ErrConflict):
		writeJSON(w, nethttp.StatusConflict, map[string]string{"error": err.Error()})
	default:
		slog.Error("document request failed", "error", err)
		writeJSON(w, nethttp.StatusInternalServerError, map[string]string{"error": "internal server error"})
	}
}
