package users

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type fakeUserRepository struct {
	createFunc func(ctx context.Context, email, passwordHash, displayName string) (User, error)
}

func (f *fakeUserRepository) Create(
	ctx context.Context,
	email, passwordHash, displayName string,
) (User, error) {
	return f.createFunc(ctx, email, passwordHash, displayName)
}

func (f *fakeUserRepository) GetByID(ctx context.Context, id string) (User, error) {
	return User{}, ErrNotFound
}

func (f *fakeUserRepository) GetByEmail(ctx context.Context, email string) (User, error) {
	return User{}, ErrNotFound
}

func TestService_Register(t *testing.T) {
	var (
		gotEmail        string
		gotPasswordHash string
		gotDisplayName  string
	)

	repo := &fakeUserRepository{
		createFunc: func(
			ctx context.Context,
			email, passwordHash, displayName string,
		) (User, error) {
			gotEmail = email
			gotPasswordHash = passwordHash
			gotDisplayName = displayName

			return User{
				ID:          "test-user-id",
				Email:       email,
				DisplayName: displayName,
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			}, nil
		},
	}

	service := NewService(repo)

	user, err := service.Register(
		context.Background(),
		"  ALICE@EXAMPLE.COM ",
		"correct-password",
		" Alice ",
	)
	if err != nil {
		t.Fatalf("register user: %v", err)
	}

	if gotEmail != "alice@example.com" {
		t.Fatalf("expected normalized email, got %q", gotEmail)
	}

	if gotDisplayName != "Alice" {
		t.Fatalf("expected trimmed display name, got %q", gotDisplayName)
	}

	if gotPasswordHash == "correct-password" || gotPasswordHash == "" {
		t.Fatal("password was not hashed")
	}

	if err := bcrypt.CompareHashAndPassword(
		[]byte(gotPasswordHash),
		[]byte("correct-password"),
	); err != nil {
		t.Fatalf("password hash does not match original password: %v", err)
	}

	if user.ID != "test-user-id" {
		t.Fatalf("expected user ID test-user-id, got %q", user.ID)
	}

	if user.PasswordHash != "" {
		t.Fatal("password hash must not be exposed by the service")
	}
}

func TestService_Register_InvalidInput(t *testing.T) {
	tests := []struct {
		name        string
		email       string
		password    string
		displayName string
		wantErr     error
	}{
		{
			name:        "invalid email",
			email:       "not-an-email",
			password:    "correct-password",
			displayName: "Alice",
			wantErr:     ErrInvalidEmail,
		},
		{
			name:        "short password",
			email:       "alice@example.com",
			password:    "short",
			displayName: "Alice",
			wantErr:     ErrInvalidPassword,
		},
		{
			name:        "long password",
			email:       "alice@example.com",
			password:    string(make([]byte, 73)),
			displayName: "Alice",
			wantErr:     ErrInvalidPassword,
		},
		{
			name:        "empty display name",
			email:       "alice@example.com",
			password:    "correct-password",
			displayName: "   ",
			wantErr:     ErrInvalidDisplayName,
		},
		{
			name:        "long display name",
			email:       "alice@example.com",
			password:    "correct-password",
			displayName: string(make([]rune, 81)),
			wantErr:     ErrInvalidDisplayName,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeUserRepository{
				createFunc: func(
					context.Context,
					string, string, string,
				) (User, error) {
					t.Fatal("repository should not be called for invalid input")
					return User{}, nil
				},
			}

			service := NewService(repo)

			_, err := service.Register(
				context.Background(),
				tt.email,
				tt.password,
				tt.displayName,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestService_Register_RepositoryError(t *testing.T) {
	repo := &fakeUserRepository{
		createFunc: func(
			context.Context,
			string, string, string,
		) (User, error) {
			return User{}, ErrEmailAlreadyExists
		},
	}

	service := NewService(repo)

	_, err := service.Register(
		context.Background(),
		"alice@example.com",
		"correct-password",
		"Alice",
	)

	if !errors.Is(err, ErrEmailAlreadyExists) {
		t.Fatalf("expected ErrEmailAlreadyExists, got %v", err)
	}
}
