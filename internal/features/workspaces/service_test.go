package workspaces

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct {
	createFunc           func(ctx context.Context, name, createdBy string) (Workspace, error)
	listByUserFunc       func(ctx context.Context, userID string) ([]Workspace, error)
	getFunc              func(ctx context.Context, workspaceID, requesterID string) (Workspace, error)
	updateFunc           func(ctx context.Context, workspaceID, name, requesterID string) (Workspace, error)
	deleteFunc           func(ctx context.Context, workspaceID, requesterID string) error
	listMembersFunc      func(ctx context.Context, workspaceID, requesterID string) ([]Member, error)
	createInvitationFunc func(ctx context.Context, invitation Invitation) (Invitation, error)
	updateMemberRoleFunc func(ctx context.Context, workspaceID, memberID, requesterID string, role Role) error
	removeMemberFunc     func(ctx context.Context, workspaceID, memberID, requesterID string) error
}

func (f *fakeRepository) CreateInvitation(ctx context.Context, invitation Invitation) (Invitation, error) {
	return f.createInvitationFunc(ctx, invitation)
}

func (f *fakeRepository) AcceptInvitation(context.Context, []byte, string) error         { return nil }
func (f *fakeRepository) RevokeInvitation(context.Context, string, string, string) error { return nil }
func (f *fakeRepository) UpdateMemberRole(ctx context.Context, workspaceID, memberID, requesterID string, role Role) error {
	if f.updateMemberRoleFunc != nil {
		return f.updateMemberRoleFunc(ctx, workspaceID, memberID, requesterID, role)
	}
	return nil
}
func (f *fakeRepository) RemoveMember(ctx context.Context, workspaceID, memberID, requesterID string) error {
	if f.removeMemberFunc != nil {
		return f.removeMemberFunc(ctx, workspaceID, memberID, requesterID)
	}
	return nil
}

func (f *fakeRepository) Create(
	ctx context.Context,
	name string,
	createdBy string,
) (Workspace, error) {
	return f.createFunc(ctx, name, createdBy)
}

func (f *fakeRepository) ListByUser(
	ctx context.Context,
	userID string,
) ([]Workspace, error) {
	return f.listByUserFunc(ctx, userID)
}

func (f *fakeRepository) Get(ctx context.Context, workspaceID, requesterID string) (Workspace, error) {
	return f.getFunc(ctx, workspaceID, requesterID)
}

func (f *fakeRepository) Update(ctx context.Context, workspaceID, name, requesterID string) (Workspace, error) {
	return f.updateFunc(ctx, workspaceID, name, requesterID)
}

func (f *fakeRepository) Delete(ctx context.Context, workspaceID, requesterID string) error {
	return f.deleteFunc(ctx, workspaceID, requesterID)
}

func (f *fakeRepository) ListMembers(
	ctx context.Context,
	workspaceID string,
	requesterID string,
) ([]Member, error) {
	return f.listMembersFunc(ctx, workspaceID, requesterID)
}

func TestService_Create(t *testing.T) {
	var (
		gotName      string
		gotCreatedBy string
	)

	repo := &fakeRepository{
		createFunc: func(
			ctx context.Context,
			name string,
			createdBy string,
		) (Workspace, error) {
			gotName = name
			gotCreatedBy = createdBy

			return Workspace{
				ID:        "workspace-123",
				Name:      name,
				CreatedBy: createdBy,
			}, nil
		},
	}

	service := NewService(repo)

	workspace, err := service.Create(
		context.Background(),
		"  Engineering  ",
		"user-123",
	)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	if gotName != "Engineering" {
		t.Errorf("name = %q, want %q", gotName, "Engineering")
	}

	if gotCreatedBy != "user-123" {
		t.Errorf("created by = %q, want %q", gotCreatedBy, "user-123")
	}

	if workspace.ID != "workspace-123" {
		t.Errorf("workspace ID = %q, want %q", workspace.ID, "workspace-123")
	}
}

func TestService_Create_InvalidInput(t *testing.T) {
	tests := []struct {
		name      string
		workspace string
		userID    string
		wantErr   error
	}{
		{
			name:      "empty name",
			workspace: "   ",
			userID:    "user-123",
			wantErr:   ErrInvalidName,
		},
		{
			name:      "name too long",
			workspace: string(make([]rune, 101)),
			userID:    "user-123",
			wantErr:   ErrInvalidName,
		},
		{
			name:      "empty user ID",
			workspace: "Engineering",
			userID:    "   ",
			wantErr:   ErrInvalidUserID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				createFunc: func(
					context.Context,
					string,
					string,
				) (Workspace, error) {
					t.Fatal("repository should not be called for invalid input")
					return Workspace{}, nil
				},
			}

			service := NewService(repo)

			_, err := service.Create(
				context.Background(),
				tt.workspace,
				tt.userID,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestService_Create_RepositoryError(t *testing.T) {
	repositoryErr := errors.New("database unavailable")

	repo := &fakeRepository{
		createFunc: func(
			context.Context,
			string,
			string,
		) (Workspace, error) {
			return Workspace{}, repositoryErr
		},
	}

	service := NewService(repo)

	_, err := service.Create(
		context.Background(),
		"Engineering",
		"user-123",
	)

	if !errors.Is(err, repositoryErr) {
		t.Fatalf("error = %v, want wrapped repository error", err)
	}
}

func TestService_ListByUser(t *testing.T) {
	repo := &fakeRepository{
		listByUserFunc: func(
			_ context.Context,
			userID string,
		) ([]Workspace, error) {
			if userID != "user-123" {
				t.Errorf("userID = %q, want user-123", userID)
			}

			return []Workspace{
				{
					ID:        "workspace-123",
					Name:      "Engineering",
					CreatedBy: userID,
				},
			}, nil
		},
	}

	service := NewService(repo)

	result, err := service.ListByUser(context.Background(), "user-123")
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("len(workspaces) = %d, want 1", len(result))
	}

	if result[0].Name != "Engineering" {
		t.Errorf("name = %q, want Engineering", result[0].Name)
	}
}

func TestService_ListByUser_InvalidUserID(t *testing.T) {
	repo := &fakeRepository{
		listByUserFunc: func(
			context.Context,
			string,
		) ([]Workspace, error) {
			t.Fatal("repository must not be called")
			return nil, nil
		},
	}

	service := NewService(repo)

	_, err := service.ListByUser(context.Background(), " ")

	if !errors.Is(err, ErrInvalidUserID) {
		t.Fatalf("error = %v, want ErrInvalidUserID", err)
	}
}

func TestService_ListByUser_RepositoryError(t *testing.T) {
	repositoryErr := errors.New("database unavailable")

	repo := &fakeRepository{
		listByUserFunc: func(
			context.Context,
			string,
		) ([]Workspace, error) {
			return nil, repositoryErr
		},
	}

	service := NewService(repo)

	_, err := service.ListByUser(context.Background(), "user-123")

	if !errors.Is(err, repositoryErr) {
		t.Fatalf("error = %v, want wrapped repository error", err)
	}
}

func TestService_GetUpdateDelete(t *testing.T) {
	const (
		workspaceID = "550e8400-e29b-41d4-a716-446655440000"
		requesterID = "550e8400-e29b-41d4-a716-446655440001"
	)
	repo := &fakeRepository{
		getFunc: func(_ context.Context, gotWorkspaceID, gotRequesterID string) (Workspace, error) {
			if gotWorkspaceID != workspaceID || gotRequesterID != requesterID {
				t.Fatalf("get args = (%q, %q)", gotWorkspaceID, gotRequesterID)
			}
			return Workspace{ID: workspaceID, Name: "Engineering"}, nil
		},
		updateFunc: func(_ context.Context, gotWorkspaceID, name, gotRequesterID string) (Workspace, error) {
			if gotWorkspaceID != workspaceID || gotRequesterID != requesterID || name != "Platform" {
				t.Fatalf("update args = (%q, %q, %q)", gotWorkspaceID, name, gotRequesterID)
			}
			return Workspace{ID: workspaceID, Name: name}, nil
		},
		deleteFunc: func(_ context.Context, gotWorkspaceID, gotRequesterID string) error {
			if gotWorkspaceID != workspaceID || gotRequesterID != requesterID {
				t.Fatalf("delete args = (%q, %q)", gotWorkspaceID, gotRequesterID)
			}
			return nil
		},
	}
	service := NewService(repo)

	workspace, err := service.Get(context.Background(), workspaceID, requesterID)
	if err != nil || workspace.Name != "Engineering" {
		t.Fatalf("Get() = %+v, %v", workspace, err)
	}
	workspace, err = service.Update(context.Background(), workspaceID, "  Platform  ", requesterID)
	if err != nil || workspace.Name != "Platform" {
		t.Fatalf("Update() = %+v, %v", workspace, err)
	}
	if err := service.Delete(context.Background(), workspaceID, requesterID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
}

func TestService_WorkspaceCRUDRejectsInvalidInput(t *testing.T) {
	service := NewService(&fakeRepository{})
	const validUserID = "550e8400-e29b-41d4-a716-446655440001"
	if _, err := service.Get(context.Background(), "invalid", validUserID); !errors.Is(err, ErrInvalidWorkspaceID) {
		t.Errorf("Get() error = %v, want ErrInvalidWorkspaceID", err)
	}
	if _, err := service.Update(context.Background(), "550e8400-e29b-41d4-a716-446655440000", " ", validUserID); !errors.Is(err, ErrInvalidName) {
		t.Errorf("Update() error = %v, want ErrInvalidName", err)
	}
	if err := service.Delete(context.Background(), "550e8400-e29b-41d4-a716-446655440000", "invalid"); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("Delete() error = %v, want ErrInvalidUserID", err)
	}
}
func TestService_ListMembers(t *testing.T) {
	const (
		workspaceID = "550e8400-e29b-41d4-a716-446655440000"
		requesterID = "550e8400-e29b-41d4-a716-446655440001"
	)

	repo := &fakeRepository{
		listMembersFunc: func(
			_ context.Context,
			gotWorkspaceID string,
			gotRequesterID string,
		) ([]Member, error) {
			if gotWorkspaceID != workspaceID {
				t.Errorf("workspaceID = %q, want %q", gotWorkspaceID, workspaceID)
			}

			if gotRequesterID != requesterID {
				t.Errorf("requesterID = %q, want %q", gotRequesterID, requesterID)
			}

			return []Member{
				{
					WorkspaceID: workspaceID,
					UserID:      requesterID,
					DisplayName: "Alice",
					Role:        RoleOwner,
				},
			}, nil
		},
	}

	service := NewService(repo)

	members, err := service.ListMembers(
		context.Background(),
		workspaceID,
		requesterID,
	)
	if err != nil {
		t.Fatalf("list members: %v", err)
	}

	if len(members) != 1 {
		t.Fatalf("member count = %d, want 1", len(members))
	}

	if members[0].DisplayName != "Alice" {
		t.Errorf("display name = %q, want Alice", members[0].DisplayName)
	}
}

func TestService_ListMembers_InvalidInput(t *testing.T) {
	tests := []struct {
		name        string
		workspaceID string
		requesterID string
		wantErr     error
	}{
		{
			name:        "empty workspace ID",
			workspaceID: "",
			requesterID: "550e8400-e29b-41d4-a716-446655440001",
			wantErr:     ErrInvalidWorkspaceID,
		},
		{
			name:        "malformed workspace ID",
			workspaceID: "not-a-uuid",
			requesterID: "550e8400-e29b-41d4-a716-446655440001",
			wantErr:     ErrInvalidWorkspaceID,
		},
		{
			name:        "empty requester ID",
			workspaceID: "550e8400-e29b-41d4-a716-446655440000",
			requesterID: " ",
			wantErr:     ErrInvalidUserID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				listMembersFunc: func(
					context.Context,
					string,
					string,
				) ([]Member, error) {
					t.Fatal("repository must not be called for invalid input")
					return nil, nil
				},
			}

			service := NewService(repo)

			_, err := service.ListMembers(
				context.Background(),
				tt.workspaceID,
				tt.requesterID,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestService_ListMembers_RepositoryError(t *testing.T) {
	repositoryErr := errors.New("database unavailable")

	repo := &fakeRepository{
		listMembersFunc: func(
			context.Context,
			string,
			string,
		) ([]Member, error) {
			return nil, repositoryErr
		},
	}

	service := NewService(repo)

	_, err := service.ListMembers(
		context.Background(),
		"550e8400-e29b-41d4-a716-446655440000",
		"550e8400-e29b-41d4-a716-446655440001",
	)

	if !errors.Is(err, repositoryErr) {
		t.Fatalf("error = %v, want wrapped repository error", err)
	}
}

func TestService_UpdateMemberRole(t *testing.T) {
	const (
		workspaceID = "550e8400-e29b-41d4-a716-446655440000"
		memberID    = "550e8400-e29b-41d4-a716-446655440001"
		requesterID = "550e8400-e29b-41d4-a716-446655440002"
	)
	var called bool
	repo := &fakeRepository{updateMemberRoleFunc: func(_ context.Context, gotWorkspaceID, gotMemberID, gotRequesterID string, role Role) error {
		called = true
		if gotWorkspaceID != workspaceID || gotMemberID != memberID || gotRequesterID != requesterID || role != RoleEditor {
			t.Errorf("unexpected repository arguments: %s %s %s %s", gotWorkspaceID, gotMemberID, gotRequesterID, role)
		}
		return nil
	}}
	if err := NewService(repo).UpdateMemberRole(context.Background(), workspaceID, memberID, requesterID, RoleEditor); err != nil {
		t.Fatalf("update member role: %v", err)
	}
	if !called {
		t.Fatal("repository was not called")
	}
}

func TestService_UpdateMemberRole_RejectsOwnerRole(t *testing.T) {
	repo := &fakeRepository{}
	err := NewService(repo).UpdateMemberRole(context.Background(),
		"550e8400-e29b-41d4-a716-446655440000",
		"550e8400-e29b-41d4-a716-446655440001",
		"550e8400-e29b-41d4-a716-446655440002",
		RoleOwner,
	)
	if !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("error = %v, want ErrInvalidRole", err)
	}
}
