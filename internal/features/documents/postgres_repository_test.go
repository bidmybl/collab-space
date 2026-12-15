package documents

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

func setupDocumentRepository(t *testing.T) *PostgresRepository {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("PostgreSQL is unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("PostgreSQL is unavailable: %v", err)
	}
	t.Cleanup(pool.Close)
	return NewPostgresRepository(pool)
}

func createDocumentTestUser(t *testing.T, repo *PostgresRepository) string {
	t.Helper()
	email := fmt.Sprintf("%s-%d@example.com", strings.ReplaceAll(t.Name(), "/", "-"), time.Now().UnixNano())
	var id string
	if err := repo.pool.QueryRow(context.Background(), `INSERT INTO users (email,password_hash,display_name) VALUES ($1,'test-hash','Test User') RETURNING id`, email).Scan(&id); err != nil {
		t.Fatalf("create test user: %v", err)
	}
	t.Cleanup(func() {
		_, err := repo.pool.Exec(context.Background(), "DELETE FROM users WHERE id=$1", id)
		if err != nil {
			t.Errorf("cleanup user: %v", err)
		}
	})
	return id
}

func TestPostgresRepository_DocumentLifecycleAndPermissions(t *testing.T) {
	repo := setupDocumentRepository(t)
	ctx := context.Background()
	ownerID := createDocumentTestUser(t, repo)
	viewerID := createDocumentTestUser(t, repo)
	var workspaceID string
	if err := repo.pool.QueryRow(ctx, `INSERT INTO workspaces (name,created_by) VALUES ('Documents test',$1) RETURNING id`, ownerID).Scan(&workspaceID); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() {
		_, err := repo.pool.Exec(ctx, "DELETE FROM workspaces WHERE id=$1", workspaceID)
		if err != nil {
			t.Errorf("cleanup workspace: %v", err)
		}
	})
	if _, err := repo.pool.Exec(ctx, `INSERT INTO workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'owner'),($1,$3,'viewer')`, workspaceID, ownerID, viewerID); err != nil {
		t.Fatalf("add members: %v", err)
	}

	if _, err := repo.Create(ctx, workspaceID, viewerID, "No access", ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer create error=%v, want ErrForbidden", err)
	}
	doc, err := repo.Create(ctx, workspaceID, ownerID, "Draft", "first")
	if err != nil {
		t.Fatalf("create document: %v", err)
	}
	if doc.Version != 1 {
		t.Fatalf("version=%d, want 1", doc.Version)
	}
	if _, err := repo.Get(ctx, workspaceID, doc.ID, viewerID); err != nil {
		t.Fatalf("viewer reads document: %v", err)
	}
	list, err := repo.ListByWorkspace(ctx, workspaceID, viewerID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list documents: len=%d err=%v", len(list), err)
	}
	if _, err := repo.Update(ctx, workspaceID, doc.ID, ownerID, "Draft 2", "second", 1); err != nil {
		t.Fatalf("update document: %v", err)
	}
	if _, err := repo.Update(ctx, workspaceID, doc.ID, ownerID, "Stale", "stale", 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale update error=%v, want ErrConflict", err)
	}
	if _, err := repo.Update(ctx, workspaceID, doc.ID, viewerID, "No write", "", 2); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer update error=%v, want ErrForbidden", err)
	}
	if err := repo.Delete(ctx, workspaceID, doc.ID, ownerID, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale delete error=%v, want ErrConflict", err)
	}
	if err := repo.Delete(ctx, workspaceID, doc.ID, ownerID, 2); err != nil {
		t.Fatalf("delete document: %v", err)
	}
	if _, err := repo.Get(ctx, workspaceID, doc.ID, ownerID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted document error=%v, want ErrNotFound", err)
	}
}
