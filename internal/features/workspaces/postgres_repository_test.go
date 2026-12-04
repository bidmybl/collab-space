package workspaces

import (
	"context"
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
		t.Fatalf("create test database pool: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping test database: %v", err)
	}

	t.Cleanup(pool.Close)

	return NewPostgresRepository(pool)
}

func createTestUser(t *testing.T, repo *PostgresRepository) string {
	t.Helper()

	email := fmt.Sprintf(
		"%s-%d@example.com",
		strings.ReplaceAll(t.Name(), "/", "-"),
		time.Now().UnixNano(),
	)

	var userID string

	err := repo.pool.QueryRow(
		context.Background(),
		`
			INSERT INTO users (email, password_hash, display_name)
			VALUES ($1, $2, $3)
			RETURNING id
		`,
		email,
		"test-password-hash",
		"Test User",
	).Scan(&userID)
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			userID,
		)
		if err != nil {
			t.Errorf("cleanup test user: %v", err)
		}
	})

	return userID
}

func TestPostgresRepository_Create(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()

	userID := createTestUser(t, repo)

	workspace, err := repo.Create(ctx, "Engineering", userID)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM workspaces WHERE id = $1",
			workspace.ID,
		)
		if err != nil {
			t.Errorf("cleanup workspace: %v", err)
		}
	})

	if workspace.ID == "" {
		t.Fatal("expected workspace ID to be set")
	}

	if workspace.Name != "Engineering" {
		t.Errorf("workspace name = %q, want %q", workspace.Name, "Engineering")
	}

	if workspace.CreatedBy != userID {
		t.Errorf("created by = %q, want %q", workspace.CreatedBy, userID)
	}

	if workspace.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be set")
	}

	if workspace.UpdatedAt.IsZero() {
		t.Error("expected UpdatedAt to be set")
	}

	var (
		memberUserID string
		role         Role
	)

	err = repo.pool.QueryRow(
		ctx,
		`
			SELECT user_id, role
			FROM workspace_members
			WHERE workspace_id = $1
		`,
		workspace.ID,
	).Scan(&memberUserID, &role)
	if err != nil {
		t.Fatalf("get workspace owner: %v", err)
	}

	if memberUserID != userID {
		t.Errorf("owner ID = %q, want %q", memberUserID, userID)
	}

	if role != RoleOwner {
		t.Errorf("owner role = %q, want %q", role, RoleOwner)
	}
}

func TestPostgresRepository_Create_UserDoesNotExist(t *testing.T) {
	repo := setupTestRepository(t)

	_, err := repo.Create(
		context.Background(),
		"Engineering",
		"00000000-0000-0000-0000-000000000000",
	)
	if err == nil {
		t.Fatal("expected error when creating workspace for a nonexistent user")
	}
}
