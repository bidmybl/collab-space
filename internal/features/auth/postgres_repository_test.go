package auth

import (
	"context"
	"crypto/sha256"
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

func hashTestToken(value string) []byte {
	hash := sha256.Sum256([]byte(value))
	return hash[:]
}

func TestPostgresRepository_CreateAndRotate(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()

	userID := createTestUser(t, repo)

	oldHash := hashTestToken("old-refresh-token")
	newHash := hashTestToken("new-refresh-token")

	expiresAt := time.Now().Add(30 * 24 * time.Hour)

	created, err := repo.Create(
		ctx,
		userID,
		"00000000-0000-0000-0000-000000000001",
		oldHash,
		expiresAt,
	)
	if err != nil {
		t.Fatalf("create refresh token: %v", err)
	}

	if created.ID == "" {
		t.Fatal("expected token ID to be set")
	}

	if created.UserID != userID {
		t.Fatalf("expected user ID %q, got %q", userID, created.UserID)
	}

	rotated, err := repo.Rotate(
		ctx,
		oldHash,
		newHash,
		time.Now().Add(30*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("rotate refresh token: %v", err)
	}

	if rotated.ID == created.ID {
		t.Fatal("expected rotation to create a new token record")
	}

	if rotated.FamilyID != created.FamilyID {
		t.Fatalf(
			"expected family ID %q, got %q",
			created.FamilyID,
			rotated.FamilyID,
		)
	}

	if rotated.UserID != userID {
		t.Fatalf("expected user ID %q, got %q", userID, rotated.UserID)
	}
}

func TestPostgresRepository_Rotate_ReuseRevokesFamily(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()

	userID := createTestUser(t, repo)

	oldHash := hashTestToken("old-refresh-token")
	newHash := hashTestToken("new-refresh-token")
	anotherHash := hashTestToken("another-refresh-token")

	_, err := repo.Create(
		ctx,
		userID,
		"00000000-0000-0000-0000-000000000002",
		oldHash,
		time.Now().Add(30*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("create refresh token: %v", err)
	}

	_, err = repo.Rotate(
		ctx,
		oldHash,
		newHash,
		time.Now().Add(30*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("first rotation: %v", err)
	}

	_, err = repo.Rotate(
		ctx,
		oldHash,
		anotherHash,
		time.Now().Add(30*24*time.Hour),
	)
	if !errors.Is(err, ErrRefreshTokenReuse) {
		t.Fatalf("expected ErrRefreshTokenReuse, got %v", err)
	}

	_, err = repo.Rotate(
		ctx,
		newHash,
		anotherHash,
		time.Now().Add(30*24*time.Hour),
	)
	if !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expected ErrInvalidRefreshToken after family revocation, got %v", err)
	}
}

func TestPostgresRepository_RevokeFamily(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()

	userID := createTestUser(t, repo)
	tokenHash := hashTestToken("refresh-token-to-revoke")

	_, err := repo.Create(
		ctx,
		userID,
		"00000000-0000-0000-0000-000000000003",
		tokenHash,
		time.Now().Add(30*24*time.Hour),
	)
	if err != nil {
		t.Fatalf("create refresh token: %v", err)
	}

	if err := repo.RevokeFamily(ctx, tokenHash); err != nil {
		t.Fatalf("revoke token family: %v", err)
	}

	_, err = repo.Rotate(
		ctx,
		tokenHash,
		hashTestToken("replacement-token"),
		time.Now().Add(30*24*time.Hour),
	)
	if !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expected ErrInvalidRefreshToken, got %v", err)
	}
}
