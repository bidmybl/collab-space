package workspaces

import (
	"bytes"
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

func TestPostgresRepository_ListByUser(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()

	user1ID := createTestUser(t, repo)
	user2ID := createTestUser(t, repo)

	ownedWorkspace, err := repo.Create(ctx, "Owned workspace", user1ID)
	if err != nil {
		t.Fatalf("create owned workspace: %v", err)
	}

	sharedWorkspace, err := repo.Create(ctx, "Shared workspace", user2ID)
	if err != nil {
		t.Fatalf("create shared workspace: %v", err)
	}

	t.Cleanup(func() {
		_, err := repo.pool.Exec(
			context.Background(),
			"DELETE FROM workspaces WHERE id IN ($1, $2)",
			ownedWorkspace.ID,
			sharedWorkspace.ID,
		)
		if err != nil {
			t.Errorf("cleanup workspaces: %v", err)
		}
	})

	_, err = repo.pool.Exec(
		ctx,
		`
			INSERT INTO workspace_members (workspace_id, user_id, role)
			VALUES ($1, $2, $3)
		`,
		sharedWorkspace.ID,
		user1ID,
		RoleEditor,
	)
	if err != nil {
		t.Fatalf("add user to shared workspace: %v", err)
	}

	result, err := repo.ListByUser(ctx, user1ID)
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("len(workspaces) = %d, want 2", len(result))
	}

	gotIDs := make(map[string]bool, len(result))
	for _, workspace := range result {
		gotIDs[workspace.ID] = true
	}

	if !gotIDs[ownedWorkspace.ID] {
		t.Error("result does not contain owned workspace")
	}

	if !gotIDs[sharedWorkspace.ID] {
		t.Error("result does not contain shared workspace")
	}

	otherUserResult, err := repo.ListByUser(ctx, user2ID)
	if err != nil {
		t.Fatalf("list workspaces for second user: %v", err)
	}

	if len(otherUserResult) != 1 {
		t.Fatalf("second user's workspace count = %d, want 1", len(otherUserResult))
	}

	if otherUserResult[0].ID != sharedWorkspace.ID {
		t.Errorf(
			"workspace ID = %q, want %q",
			otherUserResult[0].ID,
			sharedWorkspace.ID,
		)
	}
}

func TestPostgresRepository_ListByUser_Empty(t *testing.T) {
	repo := setupTestRepository(t)
	userID := createTestUser(t, repo)

	result, err := repo.ListByUser(context.Background(), userID)
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}

	if result == nil {
		t.Fatal("workspaces = nil, want empty slice")
	}

	if len(result) != 0 {
		t.Fatalf("len(workspaces) = %d, want 0", len(result))
	}
}

func TestPostgresRepository_ListMembers(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()

	ownerID := createTestUser(t, repo)
	memberID := createTestUser(t, repo)
	outsiderID := createTestUser(t, repo)

	workspace, err := repo.Create(ctx, "Engineering", ownerID)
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

	_, err = repo.pool.Exec(
		ctx,
		`
            INSERT INTO workspace_members (workspace_id, user_id, role)
            VALUES ($1, $2, $3)
        `,
		workspace.ID,
		memberID,
		RoleEditor,
	)
	if err != nil {
		t.Fatalf("add workspace member: %v", err)
	}

	members, err := repo.ListMembers(ctx, workspace.ID, ownerID)
	if err != nil {
		t.Fatalf("list members as owner: %v", err)
	}

	if len(members) != 2 {
		t.Fatalf("member count = %d, want 2", len(members))
	}

	gotRoles := make(map[string]Role, len(members))
	gotNames := make(map[string]string, len(members))

	for _, member := range members {
		gotRoles[member.UserID] = member.Role
		gotNames[member.UserID] = member.DisplayName

		if member.WorkspaceID != workspace.ID {
			t.Errorf("workspace ID = %q, want %q", member.WorkspaceID, workspace.ID)
		}
		if member.JoinedAt.IsZero() {
			t.Errorf("joined_at is zero for user %s", member.UserID)
		}
	}

	if gotRoles[ownerID] != RoleOwner {
		t.Errorf("owner role = %q, want %q", gotRoles[ownerID], RoleOwner)
	}
	if gotRoles[memberID] != RoleEditor {
		t.Errorf("member role = %q, want %q", gotRoles[memberID], RoleEditor)
	}

	if gotNames[ownerID] != "Test User" || gotNames[memberID] != "Test User" {
		t.Errorf("unexpected display names: %v", gotNames)
	}

	_, err = repo.ListMembers(ctx, workspace.ID, outsiderID)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("outsider error = %v, want ErrForbidden", err)
	}
}
func TestPostgresRepository_CreateInvitation(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()

	ownerID := createTestUser(t, repo)

	workspace, err := repo.Create(ctx, "Engineering", ownerID)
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

	tokenHash := []byte("test-token-hash")

	invitation, err := repo.CreateInvitation(ctx, Invitation{
		WorkspaceID: workspace.ID,
		Email:       "developer@example.com",
		InvitedBy:   ownerID,
		Role:        RoleEditor,
		TokenHash:   tokenHash,
		ExpiresAt:   time.Now().Add(7 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}

	if invitation.ID == "" {
		t.Fatal("expected invitation ID to be set")
	}

	if invitation.CreatedAt.IsZero() {
		t.Fatal("expected CreatedAt to be set")
	}

	if invitation.WorkspaceID != workspace.ID {
		t.Errorf("workspace ID = %q, want %q", invitation.WorkspaceID, workspace.ID)
	}

	if invitation.Email != "developer@example.com" {
		t.Errorf("email = %q, want developer@example.com", invitation.Email)
	}

	if invitation.Role != RoleEditor {
		t.Errorf("role = %q, want %q", invitation.Role, RoleEditor)
	}

	if !bytes.Equal(invitation.TokenHash, tokenHash) {
		t.Error("token hash does not match")
	}

	var storedHash []byte

	err = repo.pool.QueryRow(
		ctx,
		`
			SELECT token_hash
			FROM workspace_invitations
			WHERE id = $1
		`,
		invitation.ID,
	).Scan(&storedHash)
	if err != nil {
		t.Fatalf("get stored token hash: %v", err)
	}

	if !bytes.Equal(storedHash, tokenHash) {
		t.Error("stored token hash does not match")
	}
}

func TestPostgresRepository_AcceptInvitation(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()
	ownerID := createTestUser(t, repo)

	workspace, err := repo.Create(ctx, "Invitation acceptance", ownerID)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() {
		_, err := repo.pool.Exec(ctx, "DELETE FROM workspaces WHERE id = $1", workspace.ID)
		if err != nil {
			t.Errorf("cleanup workspace: %v", err)
		}
	})

	inviteeEmail := fmt.Sprintf("invitee-%d@example.com", time.Now().UnixNano())
	var inviteeID string
	if err := repo.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name)
		VALUES ($1, 'test-hash', 'Invitee') RETURNING id
	`, inviteeEmail).Scan(&inviteeID); err != nil {
		t.Fatalf("create invitee: %v", err)
	}
	t.Cleanup(func() {
		_, err := repo.pool.Exec(ctx, "DELETE FROM users WHERE id = $1", inviteeID)
		if err != nil {
			t.Errorf("cleanup invitee: %v", err)
		}
	})

	tokenHash := []byte("acceptance-test-token-hash")
	if _, err := repo.CreateInvitation(ctx, Invitation{
		WorkspaceID: workspace.ID,
		Email:       inviteeEmail,
		InvitedBy:   ownerID,
		Role:        RoleViewer,
		TokenHash:   tokenHash,
		ExpiresAt:   time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	if err := repo.AcceptInvitation(ctx, tokenHash, inviteeID); err != nil {
		t.Fatalf("accept invitation: %v", err)
	}

	var role Role
	if err := repo.pool.QueryRow(ctx, `
		SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2
	`, workspace.ID, inviteeID).Scan(&role); err != nil {
		t.Fatalf("find accepted member: %v", err)
	}
	if role != RoleViewer {
		t.Errorf("accepted role = %q, want %q", role, RoleViewer)
	}
	if err := repo.AcceptInvitation(ctx, tokenHash, inviteeID); !errors.Is(err, ErrInvitationNotFound) {
		t.Errorf("second acceptance error = %v, want ErrInvitationNotFound", err)
	}
}

func TestPostgresRepository_ManageMembers(t *testing.T) {
	repo := setupTestRepository(t)
	ctx := context.Background()
	ownerID := createTestUser(t, repo)
	adminID := createTestUser(t, repo)
	memberID := createTestUser(t, repo)
	workspace, err := repo.Create(ctx, "Member management", ownerID)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() {
		_, err := repo.pool.Exec(ctx, "DELETE FROM workspaces WHERE id = $1", workspace.ID)
		if err != nil {
			t.Errorf("cleanup workspace: %v", err)
		}
	})
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, 'admin'), ($1, $3, 'viewer')
	`, workspace.ID, adminID, memberID); err != nil {
		t.Fatalf("add workspace members: %v", err)
	}
	if err := repo.UpdateMemberRole(ctx, workspace.ID, memberID, ownerID, RoleEditor); err != nil {
		t.Fatalf("owner update member role: %v", err)
	}
	if err := repo.UpdateMemberRole(ctx, workspace.ID, ownerID, ownerID, RoleViewer); !errors.Is(err, ErrForbidden) {
		t.Errorf("owner role update error = %v, want ErrForbidden", err)
	}
	if err := repo.RemoveMember(ctx, workspace.ID, adminID, memberID); !errors.Is(err, ErrForbidden) {
		t.Errorf("member removal error = %v, want ErrForbidden", err)
	}
	if err := repo.RemoveMember(ctx, workspace.ID, ownerID, ownerID); !errors.Is(err, ErrForbidden) {
		t.Errorf("owner removal error = %v, want ErrForbidden", err)
	}
	if err := repo.RemoveMember(ctx, workspace.ID, memberID, adminID); err != nil {
		t.Fatalf("admin removes regular member: %v", err)
	}
}
