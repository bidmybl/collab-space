package users

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTestRepository(t *testing.T) *PostgresRepository {
	t.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Skipf("PostgreSQL is unavailable: create test database pool: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("PostgreSQL is unavailable: ping test database: %v", err)
	}

	t.Cleanup(pool.Close)

	return NewPostgresRepository(pool)
}

func uniqueTestEmail(t *testing.T) string {
	t.Helper()

	name := strings.ReplaceAll(t.Name(), "/", "-")
	return fmt.Sprintf("%s-%d@example.com", name, time.Now().UnixNano())
}

func createTestUser(t *testing.T, repo *PostgresRepository, email, displayName string) User {
	t.Helper()

	user, err := repo.Create(
		context.Background(),
		email,
		"hashed-password",
		displayName,
	)
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			user.ID,
		)
		if err != nil {
			t.Errorf("cleanup test user: %v", err)
		}
	})

	return user
}

func TestPostgresRepository_CreateAndGetByID(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()

	email := uniqueTestEmail(t)
	created := createTestUser(t, repo, email, "Alice")

	if created.ID == "" {
		t.Fatal("expected user ID to be set")
	}
	if created.Email != email {
		t.Fatalf("expected email %q, got %q", email, created.Email)
	}
	if created.DisplayName != "Alice" {
		t.Fatalf("expected display name Alice, got %q", created.DisplayName)
	}
	if created.CreatedAt.IsZero() {
		t.Fatal("expected CreatedAt to be set")
	}
	if created.UpdatedAt.IsZero() {
		t.Fatal("expected UpdatedAt to be set")
	}

	got, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("get user by ID: %v", err)
	}

	if got.ID != created.ID {
		t.Fatalf("expected ID %q, got %q", created.ID, got.ID)
	}
}

func TestPostgresRepository_GetByEmail_CaseInsensitive(t *testing.T) {
	repo := setupTestRepository(t)

	email := uniqueTestEmail(t)
	created := createTestUser(t, repo, email, "Alice")

	got, err := repo.GetByEmail(
		context.Background(),
		strings.ToUpper(email),
	)
	if err != nil {
		t.Fatalf("get user by email: %v", err)
	}

	if got.ID != created.ID {
		t.Fatalf("expected ID %q, got %q", created.ID, got.ID)
	}
}

func TestPostgresRepository_Create_DuplicateEmail(t *testing.T) {
	repo := setupTestRepository(t)

	email := uniqueTestEmail(t)
	createTestUser(t, repo, email, "Alice")

	_, err := repo.Create(
		context.Background(),
		strings.ToUpper(email),
		"another-hash",
		"Another Alice",
	)

	if !errors.Is(err, ErrEmailAlreadyExists) {
		t.Fatalf("expected ErrEmailAlreadyExists, got %v", err)
	}
}

func TestPostgresRepository_GetByID_NotFound(t *testing.T) {
	repo := setupTestRepository(t)

	_, err := repo.GetByID(
		context.Background(),
		"00000000-0000-0000-0000-000000000000",
	)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_GetByEmail_NotFound(t *testing.T) {
	repo := setupTestRepository(t)

	_, err := repo.GetByEmail(
		context.Background(),
		"missing@example.com",
	)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
