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
	createFunc     func(context.Context, string, string) (workspaces.Workspace, error)
	listByUserFunc func(context.Context, string) ([]workspaces.Workspace, error)
}

func (f fakeWorkspaceCreator) Create(
	ctx context.Context,
	name string,
	createdBy string,
) (workspaces.Workspace, error) {
	return f.createFunc(ctx, name, createdBy)
}

func (f fakeWorkspaceCreator) ListByUser(
	ctx context.Context,
	userID string,
) ([]workspaces.Workspace, error) {
	return f.listByUserFunc(ctx, userID)
}

func TestCreateWorkspace(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name             string
		body             string
		workspaceService workspaceService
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
func TestListWorkspaces(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name             string
		workspaceService workspaceService
		authHeader       string
		wantStatus       int
		wantCount        int
	}{
		{
			name: "successful list",
			workspaceService: fakeWorkspaceCreator{
				listByUserFunc: func(
					_ context.Context,
					userID string,
				) ([]workspaces.Workspace, error) {
					if userID != "user-123" {
						t.Errorf("userID = %q, want user-123", userID)
					}

					return []workspaces.Workspace{
						{
							ID:        "workspace-123",
							Name:      "Engineering",
							CreatedBy: userID,
							CreatedAt: now,
							UpdatedAt: now,
						},
					}, nil
				},
			},
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusOK,
			wantCount:  1,
		},
		{
			name: "empty list",
			workspaceService: fakeWorkspaceCreator{
				listByUserFunc: func(
					context.Context,
					string,
				) ([]workspaces.Workspace, error) {
					return []workspaces.Workspace{}, nil
				},
			},
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusOK,
			wantCount:  0,
		},
		{
			name: "service error",
			workspaceService: fakeWorkspaceCreator{
				listByUserFunc: func(
					context.Context,
					string,
				) ([]workspaces.Workspace, error) {
					return nil, errors.New("database unavailable")
				},
			},
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "service unavailable",
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "unauthorized",
			workspaceService: fakeWorkspaceCreator{
				listByUserFunc: func(
					context.Context,
					string,
				) ([]workspaces.Workspace, error) {
					t.Fatal("service must not be called without authentication")
					return nil, nil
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
				http.MethodGet,
				"/api/v1/workspaces",
				nil,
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

			if tt.wantStatus == http.StatusOK {
				var response []workspaceResponse

				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				if len(response) != tt.wantCount {
					t.Fatalf(
						"workspace count = %d, want %d",
						len(response),
						tt.wantCount,
					)
				}

				if tt.wantCount > 0 && response[0].ID != "workspace-123" {
					t.Errorf(
						"workspace ID = %q, want workspace-123",
						response[0].ID,
					)
				}
			}
		})
	}
}
