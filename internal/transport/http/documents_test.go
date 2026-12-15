package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bidmybl/collab-space/internal/features/documents"
)

type fakeDocumentService struct {
	update func(context.Context, string, string, string, string, string, int) (documents.Document, error)
}

func (fakeDocumentService) Create(context.Context, string, string, string, string) (documents.Document, error) {
	return documents.Document{}, nil
}
func (fakeDocumentService) ListByWorkspace(context.Context, string, string) ([]documents.Document, error) {
	return nil, nil
}
func (fakeDocumentService) Get(context.Context, string, string, string) (documents.Document, error) {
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
	server := newServerWithWorkspaces(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "550e8400-e29b-41d4-a716-446655440000", nil },
	}, nil, nil, service)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/550e8400-e29b-41d4-a716-446655440001/documents/550e8400-e29b-41d4-a716-446655440002", strings.NewReader(`{"title":"Updated","content":"text","expected_version":4}`))
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), documents.ErrConflict.Error()) {
		t.Fatalf("response status=%d body=%s, want conflict", rec.Code, rec.Body.String())
	}
}

func TestDocumentWriteRequiresAuthentication(t *testing.T) {
	server := newServerWithWorkspaces(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "", errors.New("invalid token") },
	}, nil, nil, fakeDocumentService{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/550e8400-e29b-41d4-a716-446655440001/documents", strings.NewReader(`{"title":"Title","content":""}`))
	req.Header.Set("Authorization", "Bearer invalid")
	rec := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusUnauthorized)
	}
}
