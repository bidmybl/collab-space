package workspaces

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{
		pool: pool,
	}
}

func (r *PostgresRepository) Create(
	ctx context.Context,
	name string,
	createdBy string,
) (Workspace, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Workspace{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	const createWorkspaceQuery = `
		INSERT INTO workspaces (name, created_by)
		VALUES ($1, $2)
		RETURNING id, name, created_by, created_at, updated_at
	`

	var workspace Workspace

	err = tx.QueryRow(
		ctx,
		createWorkspaceQuery,
		name,
		createdBy,
	).Scan(
		&workspace.ID,
		&workspace.Name,
		&workspace.CreatedBy,
		&workspace.CreatedAt,
		&workspace.UpdatedAt,
	)
	if err != nil {
		return Workspace{}, fmt.Errorf("insert workspace: %w", err)
	}

	const createOwnerQuery = `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, $3)
	`

	_, err = tx.Exec(
		ctx,
		createOwnerQuery,
		workspace.ID,
		createdBy,
		RoleOwner,
	)
	if err != nil {
		return Workspace{}, fmt.Errorf("add workspace owner: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Workspace{}, fmt.Errorf("commit transaction: %w", err)
	}

	return workspace, nil
}
func (r *PostgresRepository) ListByUser(
	ctx context.Context,
	userID string,
) ([]Workspace, error) {
	const query = `
        SELECT
            w.id,
            w.name,
            w.created_by,
            w.created_at,
            w.updated_at
        FROM workspaces AS w
        INNER JOIN workspace_members AS wm
            ON wm.workspace_id = w.id
        WHERE wm.user_id = $1
        ORDER BY w.updated_at DESC, w.id
    `

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query workspaces by user: %w", err)
	}
	defer rows.Close()

	workspaces := make([]Workspace, 0)

	for rows.Next() {
		var workspace Workspace

		if err := rows.Scan(
			&workspace.ID,
			&workspace.Name,
			&workspace.CreatedBy,
			&workspace.CreatedAt,
			&workspace.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan workspace: %w", err)
		}

		workspaces = append(workspaces, workspace)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workspaces: %w", err)
	}

	return workspaces, nil
}
