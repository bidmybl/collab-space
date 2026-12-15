package documents

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) Create(ctx context.Context, workspaceID, userID, title, content string) (Document, error) {
	var doc Document
	err := r.pool.QueryRow(ctx, `
		INSERT INTO documents (workspace_id, title, content, created_by, updated_by)
		SELECT $1, $3, $4, $2, $2
		WHERE EXISTS (SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2 AND role IN ('owner','admin','editor'))
		RETURNING id, workspace_id, title, content, version, created_by, updated_by, created_at, updated_at
	`, workspaceID, userID, title, content).Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Content, &doc.Version, &doc.CreatedBy, &doc.UpdatedBy, &doc.CreatedAt, &doc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, ErrForbidden
	}
	if err != nil {
		return Document{}, fmt.Errorf("insert document: %w", err)
	}
	return doc, nil
}

func (r *PostgresRepository) ListByWorkspace(ctx context.Context, workspaceID, userID string) ([]Document, error) {
	if err := r.ensureMember(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, workspace_id, title, content, version, created_by, updated_by, created_at, updated_at
		FROM documents WHERE workspace_id = $1 ORDER BY updated_at DESC, id
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("query workspace documents: %w", err)
	}
	defer rows.Close()
	docs := make([]Document, 0)
	for rows.Next() {
		var doc Document
		if err := rows.Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Content, &doc.Version, &doc.CreatedBy, &doc.UpdatedBy, &doc.CreatedAt, &doc.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan document: %w", err)
		}
		docs = append(docs, doc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate documents: %w", err)
	}
	return docs, nil
}

func (r *PostgresRepository) Get(ctx context.Context, workspaceID, documentID, userID string) (Document, error) {
	var doc Document
	err := r.pool.QueryRow(ctx, `
		SELECT d.id, d.workspace_id, d.title, d.content, d.version, d.created_by, d.updated_by, d.created_at, d.updated_at
		FROM documents AS d JOIN workspace_members AS m ON m.workspace_id = d.workspace_id
		WHERE d.workspace_id = $1 AND d.id = $2 AND m.user_id = $3
	`, workspaceID, documentID, userID).Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Content, &doc.Version, &doc.CreatedBy, &doc.UpdatedBy, &doc.CreatedAt, &doc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, fmt.Errorf("query document: %w", err)
	}
	return doc, nil
}

func (r *PostgresRepository) Update(ctx context.Context, workspaceID, documentID, userID, title, content string, expectedVersion int) (Document, error) {
	var doc Document
	err := r.pool.QueryRow(ctx, `
		UPDATE documents AS d SET title = $4, content = $5, version = version + 1, updated_by = $3, updated_at = NOW()
		WHERE d.workspace_id = $1 AND d.id = $2 AND d.version = $6
		AND EXISTS (SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $3 AND role IN ('owner','admin','editor'))
		RETURNING d.id, d.workspace_id, d.title, d.content, d.version, d.created_by, d.updated_by, d.created_at, d.updated_at
	`, workspaceID, documentID, userID, title, content, expectedVersion).Scan(&doc.ID, &doc.WorkspaceID, &doc.Title, &doc.Content, &doc.Version, &doc.CreatedBy, &doc.UpdatedBy, &doc.CreatedAt, &doc.UpdatedAt)
	if err == nil {
		return doc, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Document{}, fmt.Errorf("update document: %w", err)
	}
	if err := r.ensureWriter(ctx, workspaceID, userID); err != nil {
		return Document{}, err
	}
	var version int
	err = r.pool.QueryRow(ctx, `SELECT version FROM documents WHERE workspace_id = $1 AND id = $2`, workspaceID, documentID).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, fmt.Errorf("check document version: %w", err)
	}
	return Document{}, ErrConflict
}

func (r *PostgresRepository) Delete(ctx context.Context, workspaceID, documentID, userID string, expectedVersion int) error {
	result, err := r.pool.Exec(ctx, `
		DELETE FROM documents AS d WHERE d.workspace_id = $1 AND d.id = $2 AND d.version = $4
		AND EXISTS (SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $3 AND role IN ('owner','admin','editor'))
	`, workspaceID, documentID, userID, expectedVersion)
	if err != nil {
		return fmt.Errorf("delete document: %w", err)
	}
	if result.RowsAffected() == 1 {
		return nil
	}
	if err := r.ensureWriter(ctx, workspaceID, userID); err != nil {
		return err
	}
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM documents WHERE workspace_id = $1 AND id = $2)`, workspaceID, documentID).Scan(&exists); err != nil {
		return fmt.Errorf("check document: %w", err)
	}
	if !exists {
		return ErrNotFound
	}
	return ErrConflict
}

func (r *PostgresRepository) ensureMember(ctx context.Context, workspaceID, userID string) error {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2)`, workspaceID, userID).Scan(&exists); err != nil {
		return fmt.Errorf("check workspace membership: %w", err)
	}
	if !exists {
		return ErrForbidden
	}
	return nil
}

func (r *PostgresRepository) ensureWriter(ctx context.Context, workspaceID, userID string) error {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2 AND role IN ('owner','admin','editor'))`, workspaceID, userID).Scan(&exists); err != nil {
		return fmt.Errorf("check document permissions: %w", err)
	}
	if !exists {
		return ErrForbidden
	}
	return nil
}
