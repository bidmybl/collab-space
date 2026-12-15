package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bidmybl/collab-space/internal/features/documents"
	"github.com/bidmybl/collab-space/internal/platform/realtime"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/redis/go-redis/v9"
)

type fakeDocumentService struct {
	update func(context.Context, string, string, string, string, string, int) (documents.Document, error)
	get    func(context.Context, string, string, string) (documents.Document, error)
}

func (fakeDocumentService) Create(context.Context, string, string, string, string) (documents.Document, error) {
	return documents.Document{}, nil
}
func (fakeDocumentService) ListByWorkspace(context.Context, string, string) ([]documents.Document, error) {
	return nil, nil
}

func (f fakeDocumentService) Get(ctx context.Context, workspaceID, documentID, userID string) (documents.Document, error) {
	if f.get != nil {
		return f.get(ctx, workspaceID, documentID, userID)
	}
	return documents.Document{}, nil
}
func (f fakeDocumentService) Update(ctx context.Context, workspaceID, documentID, userID, title, content string, version int) (documents.Document, error) {
	if f.update != nil {
		return f.update(ctx, workspaceID, documentID, userID, title, content, version)
	}
	return documents.Document{}, nil
}
func (fakeDocumentService) Delete(context.Context, string, string, string, int) error { return nil }

func TestUpdateDocumentReturnsConflictForStaleVersion(t *testing.T) {
	service := fakeDocumentService{update: func(_ context.Context, _, _, _, _, _ string, version int) (documents.Document, error) {
		if version != 4 {
			t.Errorf("expected version=%d, want 4", version)
		}
		return documents.Document{}, documents.ErrConflict
	}}
	server := newServerWithFeatures(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "550e8400-e29b-41d4-a716-446655440000", nil },
	}, nil, nil, service, nil)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/550e8400-e29b-41d4-a716-446655440001/documents/550e8400-e29b-41d4-a716-446655440002", strings.NewReader(`{"title":"Updated","content":"text","expected_version":4}`))
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), documents.ErrConflict.Error()) {
		t.Fatalf("response status=%d body=%s, want conflict", rec.Code, rec.Body.String())
	}
}

func TestDocumentWriteRequiresAuthentication(t *testing.T) {
	server := newServerWithFeatures(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "", errors.New("invalid token") },
	}, nil, nil, fakeDocumentService{}, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/550e8400-e29b-41d4-a716-446655440001/documents", strings.NewReader(`{"title":"Title","content":""}`))
	req.Header.Set("Authorization", "Bearer invalid")
	rec := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestDocumentLivePublishesVersionedUpdates(t *testing.T) {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		t.Skip("REDIS_ADDR is not set")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("REDIS_PASSWORD")})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		t.Skipf("Redis is unavailable: %v", err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Redis client: %v", err)
		}
	}()

	const userID = "550e8400-e29b-41d4-a716-446655440000"
	const workspaceID = "550e8400-e29b-41d4-a716-446655440001"
	const documentID = "550e8400-e29b-41d4-a716-446655440002"
	updateCalls := 0
	service := fakeDocumentService{
		get: func(context.Context, string, string, string) (documents.Document, error) {
			return documents.Document{ID: documentID}, nil
		},
		update: func(_ context.Context, _, _, _, title, content string, version int) (documents.Document, error) {
			updateCalls++
			if version == 1 && updateCalls == 1 {
				return documents.Document{ID: documentID, WorkspaceID: workspaceID, Title: title, Content: content, Version: 2}, nil
			}
			return documents.Document{}, documents.ErrConflict
		},
	}
	server := newServerWithFeatures(":0", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(token string) (string, error) {
			if token != "valid" {
				return "", errors.New("invalid token")
			}
			return userID, nil
		},
	}, nil, nil, service, realtime.NewHub(client))
	httpServer := httptest.NewServer(server.server.Handler)
	defer httpServer.Close()
	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/workspaces/" + workspaceID + "/documents/" + documentID + "/live"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": []string{"Bearer valid"}}})
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()
	var snapshot documentLiveEvent
	if err := wsjson.Read(ctx, conn, &snapshot); err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if snapshot.Type != "document.snapshot" || snapshot.Document == nil || snapshot.Document.ID != documentID {
		t.Fatalf("snapshot event=%+v", snapshot)
	}
	var joined documentLiveEvent
	if err := wsjson.Read(ctx, conn, &joined); err != nil {
		t.Fatalf("read join event: %v", err)
	}
	if joined.Type != "presence.joined" || joined.UserID != userID {
		t.Fatalf("join event=%+v", joined)
	}
	presenceReq, err := http.NewRequestWithContext(ctx, http.MethodGet, httpServer.URL+"/api/v1/workspaces/"+workspaceID+"/documents/"+documentID+"/presence", nil)
	if err != nil {
		t.Fatalf("create presence request: %v", err)
	}
	presenceReq.Header.Set("Authorization", "Bearer valid")
	presenceResponse, err := http.DefaultClient.Do(presenceReq)
	if err != nil {
		t.Fatalf("get document presence: %v", err)
	}
	var presence []realtime.PresenceMember
	if err := json.NewDecoder(presenceResponse.Body).Decode(&presence); err != nil {
		_ = presenceResponse.Body.Close()
		t.Fatalf("decode presence: %v", err)
	}
	_ = presenceResponse.Body.Close()
	if presenceResponse.StatusCode != http.StatusOK || len(presence) != 1 || presence[0].UserID != userID {
		t.Fatalf("presence response status=%d members=%+v", presenceResponse.StatusCode, presence)
	}
	if err := wsjson.Write(ctx, conn, documentLiveRequest{Type: "update", Title: "Changed", Content: "new", ExpectedVersion: 1}); err != nil {
		t.Fatalf("send update: %v", err)
	}
	var updated documentLiveEvent
	if err := wsjson.Read(ctx, conn, &updated); err != nil {
		t.Fatalf("read update event: %v", err)
	}
	if updated.Type != "document.updated" || updated.Document == nil || updated.Document.Version != 2 {
		t.Fatalf("update event=%+v", updated)
	}
	if err := wsjson.Write(ctx, conn, documentLiveRequest{Type: "update", Title: "Stale", Content: "old", ExpectedVersion: 1}); err != nil {
		t.Fatalf("send stale update: %v", err)
	}
	var conflict documentLiveEvent
	if err := wsjson.Read(ctx, conn, &conflict); err != nil {
		t.Fatalf("read conflict: %v", err)
	}
	if conflict.Type != "conflict" || conflict.Error != documents.ErrConflict.Error() {
		t.Fatalf("conflict event=%+v", conflict)
	}
}

func TestPresenceUnavailableWithoutRealtimeService(t *testing.T) {
	server := newServerWithFeatures(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "user", nil },
	}, nil, nil, fakeDocumentService{get: func(context.Context, string, string, string) (documents.Document, error) {
		return documents.Document{}, documents.ErrNotFound
	}}, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/550e8400-e29b-41d4-a716-446655440001/documents/550e8400-e29b-41d4-a716-446655440002/presence", nil)
	req.Header.Set("Authorization", "Bearer valid")
	rec := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}
