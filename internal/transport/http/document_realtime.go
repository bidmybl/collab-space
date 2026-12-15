package http

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bidmybl/collab-space/internal/features/documents"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type documentLiveEvent struct {
	Type     string              `json:"type"`
	Document *documents.Document `json:"document,omitempty"`
	UserID   string              `json:"user_id,omitempty"`
	Error    string              `json:"error,omitempty"`
}

type documentLiveRequest struct {
	Type            string `json:"type"`
	Title           string `json:"title"`
	Content         string `json:"content"`
	ExpectedVersion int    `json:"expected_version"`
}

func (s *Server) documentPresence(w nethttp.ResponseWriter, r *nethttp.Request) {
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.documentService == nil || s.realtimeHub == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "realtime service unavailable"})
		return
	}
	workspaceID, documentID := r.PathValue("workspaceID"), r.PathValue("documentID")
	_, err := s.documentService.Get(r.Context(), workspaceID, documentID, userID)
	if err != nil {
		s.writeDocumentError(w, err)
		return
	}
	presence, err := s.realtimeHub.Presence(r.Context(), documentID)
	if err != nil {
		slog.Error("read document presence", "error", err)
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "realtime service unavailable"})
		return
	}
	writeJSON(w, nethttp.StatusOK, presence)
}

func (s *Server) documentLive(w nethttp.ResponseWriter, r *nethttp.Request) {
	userID, ok := r.Context().Value(userIDContextKey).(string)
	if !ok || userID == "" {
		writeJSON(w, nethttp.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if cookieAuth, _ := r.Context().Value(cookieAuthContextKey).(bool); cookieAuth && !sameOrigin(r) {
		writeJSON(w, nethttp.StatusForbidden, map[string]string{"error": "cross-origin WebSocket request rejected"})
		return
	}
	if s.documentService == nil || s.realtimeHub == nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{"error": "realtime service unavailable"})
		return
	}
	workspaceID, documentID := r.PathValue("workspaceID"), r.PathValue("documentID")
	document, err := s.documentService.Get(r.Context(), workspaceID, documentID, userID)
	if err != nil {
		s.writeDocumentError(w, err)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(1 << 20)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sessionBytes := make([]byte, 16)
	if _, err := rand.Read(sessionBytes); err != nil {
		_ = conn.Close(websocket.StatusInternalError, "session setup failed")
		return
	}
	sessionID := hex.EncodeToString(sessionBytes)
	sub, err := s.realtimeHub.Subscribe(ctx, documentID)
	if err != nil {
		_ = conn.Close(websocket.StatusInternalError, "realtime unavailable")
		return
	}
	defer func() { _ = sub.Close() }()
	if err := s.realtimeHub.Join(ctx, documentID, sessionID, userID); err != nil {
		_ = conn.Close(websocket.StatusInternalError, "realtime unavailable")
		return
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cleanupCancel()
		_ = s.realtimeHub.Leave(cleanupCtx, documentID, sessionID)
		_ = s.publishDocumentEvent(cleanupCtx, documentID, documentLiveEvent{Type: "presence.left", UserID: userID})
	}()
	if err := s.publishDocumentEvent(ctx, documentID, documentLiveEvent{Type: "presence.joined", UserID: userID}); err != nil {
		_ = conn.Close(websocket.StatusInternalError, "realtime unavailable")
		return
	}
	if err := wsjson.Write(ctx, conn, documentLiveEvent{Type: "document.snapshot", Document: &document}); err != nil {
		return
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			var message documentLiveRequest
			if err := wsjson.Read(ctx, conn, &message); err != nil {
				return
			}
			if message.Type != "update" {
				_ = wsjson.Write(ctx, conn, documentLiveEvent{Type: "error", Error: "unsupported message type"})
				continue
			}
			doc, err := s.documentService.Update(ctx, workspaceID, documentID, userID, message.Title, message.Content, message.ExpectedVersion)
			if err != nil {
				kind := "error"
				message := "document update failed"
				if errors.Is(err, documents.ErrConflict) {
					kind = "conflict"
					message = documents.ErrConflict.Error()
				} else if errors.Is(err, documents.ErrForbidden) {
					message = documents.ErrForbidden.Error()
				} else if errors.Is(err, documents.ErrInvalidInput) || errors.Is(err, documents.ErrInvalidVersion) {
					message = "invalid document update"
				}
				_ = wsjson.Write(ctx, conn, documentLiveEvent{Type: kind, Error: message})
				continue
			}
			if err := s.publishDocumentEvent(ctx, documentID, documentLiveEvent{Type: "document.updated", UserID: userID, Document: &doc}); err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-readDone:
			return
		case <-ticker.C:
			if err := s.realtimeHub.Heartbeat(ctx, documentID, sessionID, userID); err != nil {
				return
			}
		case message, open := <-sub.Channel():
			if !open {
				return
			}
			var event documentLiveEvent
			if err := json.Unmarshal([]byte(message.Payload), &event); err != nil {
				continue
			}
			writeCtx, writeCancel := context.WithTimeout(ctx, 5*time.Second)
			err := wsjson.Write(writeCtx, conn, event)
			writeCancel()
			if err != nil {
				return
			}
		}
	}
}

func sameOrigin(r *nethttp.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

func (s *Server) publishDocumentEvent(ctx context.Context, documentID string, event documentLiveEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return s.realtimeHub.Publish(ctx, documentID, payload)
}
