package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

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
	userID string,
	familyID string,
	tokenHash []byte,
	expiresAt time.Time,
) (RefreshToken, error) {
	if len(tokenHash) != 32 {
		return RefreshToken{}, ErrInvalidTokenHash
	}

	const query = `
		INSERT INTO refresh_tokens (
			user_id,
			family_id,
			token_hash,
			expires_at
		)
		VALUES ($1, $2, $3, $4)
		RETURNING id, user_id, family_id, expires_at, created_at
	`

	var token RefreshToken

	err := r.pool.QueryRow(
		ctx,
		query,
		userID,
		familyID,
		tokenHash,
		expiresAt,
	).Scan(
		&token.ID,
		&token.UserID,
		&token.FamilyID,
		&token.ExpiresAt,
		&token.CreatedAt,
	)
	if err != nil {
		return RefreshToken{}, fmt.Errorf("create refresh token: %w", err)
	}

	return token, nil
}

func (r *PostgresRepository) Rotate(
	ctx context.Context,
	oldTokenHash []byte,
	newTokenHash []byte,
	newExpiresAt time.Time,
) (RefreshToken, error) {
	if len(oldTokenHash) != 32 || len(newTokenHash) != 32 {
		return RefreshToken{}, ErrInvalidTokenHash
	}

	if !newExpiresAt.After(time.Now()) {
		return RefreshToken{}, errors.New("new refresh token expiry must be in the future")
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return RefreshToken{}, fmt.Errorf("begin refresh token rotation: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	const selectQuery = `
		SELECT id, user_id, family_id, expires_at, consumed_at, revoked_at
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`

	var (
		oldToken   RefreshToken
		consumedAt *time.Time
		revokedAt  *time.Time
	)

	err = tx.QueryRow(ctx, selectQuery, oldTokenHash).Scan(
		&oldToken.ID,
		&oldToken.UserID,
		&oldToken.FamilyID,
		&oldToken.ExpiresAt,
		&consumedAt,
		&revokedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshToken{}, ErrInvalidRefreshToken
	}
	if err != nil {
		return RefreshToken{}, fmt.Errorf("get refresh token for rotation: %w", err)
	}

	// A consumed token was presented again.
	// Revoke every token belonging to this session.
	if consumedAt != nil {
		const revokeFamilyQuery = `
			UPDATE refresh_tokens
			SET revoked_at = COALESCE(revoked_at, NOW())
			WHERE family_id = $1
		`

		if _, err := tx.Exec(ctx, revokeFamilyQuery, oldToken.FamilyID); err != nil {
			return RefreshToken{}, fmt.Errorf("revoke refresh token family: %w", err)
		}

		if err := tx.Commit(ctx); err != nil {
			return RefreshToken{}, fmt.Errorf("commit refresh token family revocation: %w", err)
		}

		return RefreshToken{}, ErrRefreshTokenReuse
	}

	if revokedAt != nil || !oldToken.ExpiresAt.After(time.Now()) {
		return RefreshToken{}, ErrInvalidRefreshToken
	}

	const consumeQuery = `
		UPDATE refresh_tokens
		SET consumed_at = NOW()
		WHERE id = $1
	`

	if _, err := tx.Exec(ctx, consumeQuery, oldToken.ID); err != nil {
		return RefreshToken{}, fmt.Errorf("consume old refresh token: %w", err)
	}

	const insertQuery = `
		INSERT INTO refresh_tokens (
			user_id,
			family_id,
			token_hash,
			expires_at
		)
		VALUES ($1, $2, $3, $4)
		RETURNING id, user_id, family_id, expires_at, created_at
	`

	var newToken RefreshToken

	err = tx.QueryRow(
		ctx,
		insertQuery,
		oldToken.UserID,
		oldToken.FamilyID,
		newTokenHash,
		newExpiresAt,
	).Scan(
		&newToken.ID,
		&newToken.UserID,
		&newToken.FamilyID,
		&newToken.ExpiresAt,
		&newToken.CreatedAt,
	)
	if err != nil {
		return RefreshToken{}, fmt.Errorf("create rotated refresh token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return RefreshToken{}, fmt.Errorf("commit refresh token rotation: %w", err)
	}

	return newToken, nil
}

func (r *PostgresRepository) RevokeFamily(
	ctx context.Context,
	tokenHash []byte,
) error {
	if len(tokenHash) != 32 {
		return ErrInvalidTokenHash
	}

	const query = `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE family_id = (
			SELECT family_id
			FROM refresh_tokens
			WHERE token_hash = $1
		)
		AND revoked_at IS NULL
	`

	result, err := r.pool.Exec(ctx, query, tokenHash)
	if err != nil {
		return fmt.Errorf("revoke refresh token family: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrInvalidRefreshToken
	}

	return nil
}
