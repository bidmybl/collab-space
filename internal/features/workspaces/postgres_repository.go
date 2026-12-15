package workspaces

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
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

func (r *PostgresRepository) ListMembers(
	ctx context.Context,
	workspaceID string,
	requesterID string,
) ([]Member, error) {
	const query = `
        SELECT
            wm.workspace_id,
            wm.user_id,
            u.display_name,
            wm.role,
            wm.joined_at
        FROM workspace_members AS wm
        INNER JOIN users AS u
            ON u.id = wm.user_id
        WHERE wm.workspace_id = $1
          AND EXISTS (
              SELECT 1
              FROM workspace_members AS requester
              WHERE requester.workspace_id = wm.workspace_id
                AND requester.user_id = $2
          )
        ORDER BY wm.joined_at, wm.user_id
    `

	rows, err := r.pool.Query(ctx, query, workspaceID, requesterID)
	if err != nil {
		return nil, fmt.Errorf("query workspace members: %w", err)
	}
	defer rows.Close()

	members := make([]Member, 0)

	for rows.Next() {
		var member Member

		if err := rows.Scan(
			&member.WorkspaceID,
			&member.UserID,
			&member.DisplayName,
			&member.Role,
			&member.JoinedAt,
		); err != nil {
			return nil, fmt.Errorf("scan workspace member: %w", err)
		}

		members = append(members, member)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workspace members: %w", err)
	}

	if len(members) == 0 {
		return nil, ErrForbidden
	}

	return members, nil
}
func (r *PostgresRepository) CreateInvitation(
	ctx context.Context,
	invitation Invitation,
) (Invitation, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Invitation{}, fmt.Errorf("begin invitation transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var role Role
	err = tx.QueryRow(ctx, `
		SELECT role
		FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2
		FOR UPDATE
	`, invitation.WorkspaceID, invitation.InvitedBy).Scan(&role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Invitation{}, ErrForbidden
		}
		return Invitation{}, fmt.Errorf("check invitation permissions: %w", err)
	}
	if role != RoleOwner && role != RoleAdmin {
		return Invitation{}, ErrForbidden
	}

	const query = `
		INSERT INTO workspace_invitations (
			workspace_id,
			email,
			invited_by,
			role,
			token_hash,
			expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at
	`

	err = tx.QueryRow(ctx, query,
		invitation.WorkspaceID,
		invitation.Email,
		invitation.InvitedBy,
		invitation.Role,
		invitation.TokenHash,
		invitation.ExpiresAt,
	).Scan(
		&invitation.ID,
		&invitation.CreatedAt,
	)
	if err != nil {
		return Invitation{}, fmt.Errorf("create workspace invitation: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Invitation{}, fmt.Errorf("commit invitation transaction: %w", err)
	}

	return invitation, nil
}
