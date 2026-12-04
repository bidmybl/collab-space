package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bidmybl/collab-space/internal/features/workspaces"
)

type fakeWorkspaceCreator struct {
	createFunc func(context.Context, string, string) (workspaces.Workspace, error)
}

func (f fakeWorkspaceCreator) Create(
	ctx context.Context,
	name string,
	createdBy string,
) (workspaces.Workspace, error) {
	return f.createFunc(ctx, name, createdBy)
}

func TestCreateWorkspace(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name             string
		body             string
		workspaceService workspaceCreator
		authHeader       string
		wantStatus       int
	}{
		{
			name: "successful creation",
			body: `{"name":"Engineering"}`,
			workspaceService: fakeWorkspaceCreator{
				createFunc: func(
					_ context.Context,
					name string,
					createdBy string,
				) (workspaces.Workspace, error) {
					if name != "Engineering" {
						t.Errorf("name = %q, want Engineering", name)
					}
					if createdBy != "user-123" {
						t.Errorf("createdBy = %q, want user-123", createdBy)
					}

					return workspaces.Workspace{
						ID:        "workspace-123",
						Name:      name,
						CreatedBy: createdBy,
						CreatedAt: now,
						UpdatedAt: now,
					}, nil
				},
			},
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusCreated,
		},
		{
			name: "invalid workspace name",
			body: `{"name":"   "}`,
			workspaceService: fakeWorkspaceCreator{
				createFunc: func(
					context.Context,
					string,
					string,
				) (workspaces.Workspace, error) {
					return workspaces.Workspace{}, workspaces.ErrInvalidName
				},
			},
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "internal service error",
			body: `{"name":"Engineering"}`,
			workspaceService: fakeWorkspaceCreator{
				createFunc: func(
					context.Context,
					string,
					string,
				) (workspaces.Workspace, error) {
					return workspaces.Workspace{}, errors.New("database unavailable")
				},
			},
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "invalid JSON",
			body:       `{"name":`,
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "unknown JSON field",
			body:       `{"name":"Engineering","created_by":"another-user"}`,
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "workspace service unavailable",
			body:       `{"name":"Engineering"}`,
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "unauthorized",
			body: `{"name":"Engineering"}`,
			workspaceService: fakeWorkspaceCreator{
				createFunc: func(
					context.Context,
					string,
					string,
				) (workspaces.Workspace, error) {
					t.Fatal("service must not be called without authentication")
					return workspaces.Workspace{}, nil
				},
			},
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokenManager := fakeTokenManager{
				validateFunc: func(token string) (string, error) {
					if token != "valid-token" {
						return "", errors.New("invalid token")
					}
					return "user-123", nil
				},
			}

			server := newServerWithWorkspaces(
				":8080",
				fakeDatabase{},
				fakeRedis{},
				nil,
				tokenManager,
				nil,
				tt.workspaceService,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/workspaces",
				strings.NewReader(tt.body),
			)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			rec := httptest.NewRecorder()
			server.server.Handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf(
					"status = %d, want %d; body = %s",
					rec.Code,
					tt.wantStatus,
					rec.Body.String(),
				)
			}

			if tt.name == "successful creation" {
				var response workspaceResponse

				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				if response.ID != "workspace-123" {
					t.Errorf("ID = %q, want workspace-123", response.ID)
				}
				if response.CreatedBy != "user-123" {
					t.Errorf("CreatedBy = %q, want user-123", response.CreatedBy)
				}
			}
		})
	}
}
