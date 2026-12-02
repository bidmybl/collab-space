package users

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type fakeUserRepository struct {
	createFunc     func(ctx context.Context, email, passwordHash, displayName string) (User, error)
	getByEmailFunc func(ctx context.Context, email string) (User, error)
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

func (f *fakeUserRepository) GetByEmail(
	ctx context.Context,
	email string,
) (User, error) {
	if f.getByEmailFunc == nil {
		return User{}, ErrNotFound
	}

	return f.getByEmailFunc(ctx, email)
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

func TestService_Login(t *testing.T) {
	password := "correct-password"

	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	var gotEmail string

	repo := &fakeUserRepository{
		getByEmailFunc: func(
			ctx context.Context,
			email string,
		) (User, error) {
			gotEmail = email

			return User{
				ID:           "user-123",
				Email:        email,
				PasswordHash: string(passwordHash),
				DisplayName:  "Alice",
			}, nil
		},
	}

	service := NewService(repo)

	user, err := service.Login(
		context.Background(),
		" ALICE@EXAMPLE.COM ",
		password,
	)
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	if gotEmail != "alice@example.com" {
		t.Fatalf("expected normalized email, got %q", gotEmail)
	}

	if user.ID != "user-123" {
		t.Fatalf("expected user ID user-123, got %q", user.ID)
	}

	if user.PasswordHash != "" {
		t.Fatal("password hash must not be exposed")
	}
}

func TestService_Login_InvalidCredentials(t *testing.T) {
	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte("correct-password"),
		bcrypt.DefaultCost,
	)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	tests := []struct {
		name string
		repo *fakeUserRepository
	}{
		{
			name: "user not found",
			repo: &fakeUserRepository{
				getByEmailFunc: func(
					context.Context,
					string,
				) (User, error) {
					return User{}, ErrNotFound
				},
			},
		},
		{
			name: "wrong password",
			repo: &fakeUserRepository{
				getByEmailFunc: func(
					context.Context,
					string,
				) (User, error) {
					return User{
						ID:           "user-123",
						PasswordHash: string(passwordHash),
					}, nil
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewService(tt.repo)

			_, err := service.Login(
				context.Background(),
				"alice@example.com",
				"wrong-password",
			)

			if !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf(
					"expected ErrInvalidCredentials, got %v",
					err,
				)
			}
		})
	}
}

func TestService_Login_RepositoryError(t *testing.T) {
	repoErr := errors.New("database unavailable")

	repo := &fakeUserRepository{
		getByEmailFunc: func(
			context.Context,
			string,
		) (User, error) {
			return User{}, repoErr
		},
	}

	service := NewService(repo)

	_, err := service.Login(
		context.Background(),
		"alice@example.com",
		"correct-password",
	)

	if !errors.Is(err, repoErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}
