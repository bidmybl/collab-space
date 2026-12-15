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
	createFunc           func(context.Context, string, string) (workspaces.Workspace, error)
	listByUserFunc       func(context.Context, string) ([]workspaces.Workspace, error)
	getFunc              func(context.Context, string, string) (workspaces.Workspace, error)
	updateFunc           func(context.Context, string, string, string) (workspaces.Workspace, error)
	deleteFunc           func(context.Context, string, string) error
	createInvitationFunc func(context.Context, string, string, string, workspaces.Role) (workspaces.CreatedInvitation, error)
	acceptInvitationFunc func(context.Context, string, string) error
	listMembersFunc      func(context.Context, string, string) ([]workspaces.Member, error)
	updateMemberRoleFunc func(context.Context, string, string, string, workspaces.Role) error
	removeMemberFunc     func(context.Context, string, string, string) error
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

func (f fakeWorkspaceCreator) Get(ctx context.Context, workspaceID, requesterID string) (workspaces.Workspace, error) {
	if f.getFunc != nil {
		return f.getFunc(ctx, workspaceID, requesterID)
	}
	return workspaces.Workspace{}, errors.New("unexpected get workspace request")
}

func (f fakeWorkspaceCreator) Update(ctx context.Context, workspaceID, name, requesterID string) (workspaces.Workspace, error) {
	if f.updateFunc != nil {
		return f.updateFunc(ctx, workspaceID, name, requesterID)
	}
	return workspaces.Workspace{}, errors.New("unexpected update workspace request")
}

func (f fakeWorkspaceCreator) Delete(ctx context.Context, workspaceID, requesterID string) error {
	if f.deleteFunc != nil {
		return f.deleteFunc(ctx, workspaceID, requesterID)
	}
	return errors.New("unexpected delete workspace request")
}

func (f fakeWorkspaceCreator) ListMembers(
	ctx context.Context,
	workspaceID string,
	requesterID string,
) ([]workspaces.Member, error) {
	return f.listMembersFunc(ctx, workspaceID, requesterID)
}

func (f fakeWorkspaceCreator) CreateInvitation(ctx context.Context, workspaceID, email, invitedBy string, role workspaces.Role) (workspaces.CreatedInvitation, error) {
	if f.createInvitationFunc != nil {
		return f.createInvitationFunc(ctx, workspaceID, email, invitedBy, role)
	}
	return workspaces.CreatedInvitation{}, errors.New("unexpected invitation request")
}

func (f fakeWorkspaceCreator) AcceptInvitation(ctx context.Context, token, userID string) error {
	if f.acceptInvitationFunc != nil {
		return f.acceptInvitationFunc(ctx, token, userID)
	}
	return nil
}
func (fakeWorkspaceCreator) RevokeInvitation(context.Context, string, string, string) error {
	return nil
}

func (f fakeWorkspaceCreator) UpdateMemberRole(ctx context.Context, workspaceID, memberID, requesterID string, role workspaces.Role) error {
	if f.updateMemberRoleFunc != nil {
		return f.updateMemberRoleFunc(ctx, workspaceID, memberID, requesterID, role)
	}
	return nil
}
func (f fakeWorkspaceCreator) RemoveMember(ctx context.Context, workspaceID, memberID, requesterID string) error {
	if f.removeMemberFunc != nil {
		return f.removeMemberFunc(ctx, workspaceID, memberID, requesterID)
	}
	return nil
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

func TestWorkspaceCRUDHandlers(t *testing.T) {
	const workspaceID = "550e8400-e29b-41d4-a716-446655440000"
	tokenManager := fakeTokenManager{validateFunc: func(token string) (string, error) {
		if token != "valid-token" {
			return "", errors.New("invalid token")
		}
		return "owner-id", nil
	}}
	service := fakeWorkspaceCreator{
		getFunc: func(_ context.Context, gotWorkspaceID, requesterID string) (workspaces.Workspace, error) {
			if gotWorkspaceID != workspaceID || requesterID != "owner-id" {
				t.Fatalf("get args = (%q, %q)", gotWorkspaceID, requesterID)
			}
			return workspaces.Workspace{ID: workspaceID, Name: "Engineering"}, nil
		},
		updateFunc: func(_ context.Context, gotWorkspaceID, name, requesterID string) (workspaces.Workspace, error) {
			if gotWorkspaceID != workspaceID || name != "Platform" || requesterID != "owner-id" {
				t.Fatalf("update args = (%q, %q, %q)", gotWorkspaceID, name, requesterID)
			}
			return workspaces.Workspace{ID: workspaceID, Name: name}, nil
		},
		deleteFunc: func(_ context.Context, gotWorkspaceID, requesterID string) error {
			if gotWorkspaceID != workspaceID || requesterID != "owner-id" {
				t.Fatalf("delete args = (%q, %q)", gotWorkspaceID, requesterID)
			}
			return nil
		},
	}
	server := newServerWithWorkspaces(":8080", fakeDatabase{}, fakeRedis{}, nil, tokenManager, nil, service)

	getRequest := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+workspaceID, nil)
	getRequest.Header.Set("Authorization", "Bearer valid-token")
	getRecorder := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(getRecorder, getRequest)
	if getRecorder.Code != http.StatusOK || !strings.Contains(getRecorder.Body.String(), `"name":"Engineering"`) {
		t.Fatalf("GET status=%d body=%s", getRecorder.Code, getRecorder.Body.String())
	}

	updateRequest := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+workspaceID, strings.NewReader(`{"name":"Platform"}`))
	updateRequest.Header.Set("Authorization", "Bearer valid-token")
	updateRecorder := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(updateRecorder, updateRequest)
	if updateRecorder.Code != http.StatusOK || !strings.Contains(updateRecorder.Body.String(), `"name":"Platform"`) {
		t.Fatalf("PUT status=%d body=%s", updateRecorder.Code, updateRecorder.Body.String())
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/"+workspaceID, nil)
	deleteRequest.Header.Set("Authorization", "Bearer valid-token")
	deleteRecorder := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(deleteRecorder, deleteRequest)
	if deleteRecorder.Code != http.StatusNoContent {
		t.Fatalf("DELETE status=%d body=%s", deleteRecorder.Code, deleteRecorder.Body.String())
	}
}

func TestWorkspaceCRUDHandlerErrors(t *testing.T) {
	const workspaceID = "550e8400-e29b-41d4-a716-446655440000"
	server := newServerWithWorkspaces(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "owner-id", nil },
	}, nil, fakeWorkspaceCreator{
		getFunc: func(context.Context, string, string) (workspaces.Workspace, error) {
			return workspaces.Workspace{}, workspaces.ErrNotFound
		},
		updateFunc: func(context.Context, string, string, string) (workspaces.Workspace, error) {
			return workspaces.Workspace{}, workspaces.ErrForbidden
		},
	})

	for _, test := range []struct {
		method string
		path   string
		body   string
		auth   bool
		want   int
	}{
		{method: http.MethodGet, path: "/api/v1/workspaces/" + workspaceID, auth: true, want: http.StatusNotFound},
		{method: http.MethodPut, path: "/api/v1/workspaces/" + workspaceID, body: `{"name":"Denied"}`, auth: true, want: http.StatusForbidden},
		{method: http.MethodGet, path: "/api/v1/workspaces/" + workspaceID, want: http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
		if test.auth {
			req.Header.Set("Authorization", "Bearer valid")
		}
		rec := httptest.NewRecorder()
		server.server.Handler.ServeHTTP(rec, req)
		if rec.Code != test.want {
			t.Errorf("%s %s status=%d, want %d; body=%s", test.method, test.path, rec.Code, test.want, rec.Body.String())
		}
	}
}

func TestInvitationConflictsReturnConflict(t *testing.T) {
	server := newServerWithWorkspaces(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "550e8400-e29b-41d4-a716-446655440000", nil },
	}, nil, fakeWorkspaceCreator{
		createInvitationFunc: func(context.Context, string, string, string, workspaces.Role) (workspaces.CreatedInvitation, error) {
			return workspaces.CreatedInvitation{}, workspaces.ErrInvitationExists
		},
		acceptInvitationFunc: func(context.Context, string, string) error {
			return workspaces.ErrAlreadyMember
		},
	})

	requests := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodPost, path: "/api/v1/workspaces/550e8400-e29b-41d4-a716-446655440001/invitations", body: `{"email":"member@example.com","role":"viewer"}`},
		{method: http.MethodPost, path: "/api/v1/workspace-invitations/accept", body: `{"token":"invitation-token"}`},
	}
	for _, test := range requests {
		req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
		req.Header.Set("Authorization", "Bearer valid")
		recorder := httptest.NewRecorder()
		server.server.Handler.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusConflict {
			t.Errorf("%s %s status=%d, want %d; body=%s", test.method, test.path, recorder.Code, http.StatusConflict, recorder.Body.String())
		}
	}
}

func TestListWorkspaceMembers(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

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
				listMembersFunc: func(
					_ context.Context,
					workspaceID string,
					requesterID string,
				) ([]workspaces.Member, error) {
					if workspaceID != "workspace-123" {
						t.Errorf("workspaceID = %q, want workspace-123", workspaceID)
					}
					if requesterID != "user-123" {
						t.Errorf("requesterID = %q, want user-123", requesterID)
					}

					return []workspaces.Member{
						{
							WorkspaceID: "workspace-123",
							UserID:      "user-123",
							DisplayName: "Alice",
							Role:        workspaces.RoleOwner,
							JoinedAt:    now,
						},
						{
							WorkspaceID: "workspace-123",
							UserID:      "user-456",
							DisplayName: "Bob",
							Role:        workspaces.RoleEditor,
							JoinedAt:    now,
						},
					}, nil
				},
			},
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusOK,
			wantCount:  2,
		},
		{
			name: "requester is not a member",
			workspaceService: fakeWorkspaceCreator{
				listMembersFunc: func(
					context.Context,
					string,
					string,
				) ([]workspaces.Member, error) {
					return nil, workspaces.ErrForbidden
				},
			},
			authHeader: "Bearer valid-token",
			wantStatus: http.StatusForbidden,
		},
		{
			name: "service error",
			workspaceService: fakeWorkspaceCreator{
				listMembersFunc: func(
					context.Context,
					string,
					string,
				) ([]workspaces.Member, error) {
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
				listMembersFunc: func(
					context.Context,
					string,
					string,
				) ([]workspaces.Member, error) {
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
				"/api/v1/workspaces/workspace-123/members",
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
				var response []workspaceMemberResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				if len(response) != tt.wantCount {
					t.Fatalf("member count = %d, want %d", len(response), tt.wantCount)
				}

				if response[0].DisplayName != "Alice" {
					t.Errorf("display name = %q, want Alice", response[0].DisplayName)
				}
				if response[0].Role != "owner" {
					t.Errorf("role = %q, want owner", response[0].Role)
				}
			}
		})
	}
}

func TestUpdateWorkspaceMemberRole(t *testing.T) {
	service := fakeWorkspaceCreator{updateMemberRoleFunc: func(_ context.Context, workspaceID, memberID, requesterID string, role workspaces.Role) error {
		if workspaceID != "workspace-123" || memberID != "member-456" || requesterID != "user-123" || role != workspaces.RoleEditor {
			t.Errorf("unexpected update arguments: %s %s %s %s", workspaceID, memberID, requesterID, role)
		}
		return nil
	}}
	server := newServerWithWorkspaces(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "user-123", nil },
	}, nil, service)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/workspace-123/members/member-456", strings.NewReader(`{"role":"editor"}`))
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
}

func TestRemoveWorkspaceMember(t *testing.T) {
	service := fakeWorkspaceCreator{removeMemberFunc: func(_ context.Context, workspaceID, memberID, requesterID string) error {
		if workspaceID != "workspace-123" || memberID != "member-456" || requesterID != "user-123" {
			t.Errorf("unexpected remove arguments: %s %s %s", workspaceID, memberID, requesterID)
		}
		return nil
	}}
	server := newServerWithWorkspaces(":8080", fakeDatabase{}, fakeRedis{}, nil, fakeTokenManager{
		validateFunc: func(string) (string, error) { return "user-123", nil },
	}, nil, service)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/workspace-123/members/member-456", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	server.server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
}
