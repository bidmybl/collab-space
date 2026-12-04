package workspaces

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct {
	createFunc func(ctx context.Context, name, createdBy string) (Workspace, error)
}

func (f *fakeRepository) Create(
	ctx context.Context,
	name string,
	createdBy string,
) (Workspace, error) {
	return f.createFunc(ctx, name, createdBy)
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
