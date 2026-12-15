package workspaces

import (
	"errors"
	"time"
)

var (
	ErrNotFound           = errors.New("workspace not found")
	ErrForbidden          = errors.New("insufficient permissions")
	ErrInvalidName        = errors.New("invalid workspace name")
	ErrInvalidUserID      = errors.New("invalid user ID")
	ErrInvalidWorkspaceID = errors.New("invalid workspace ID")
	ErrInvalidEmail       = errors.New("invalid email")
	ErrInvalidRole        = errors.New("invalid invitation role")
	ErrInvitationNotFound = errors.New("invitation not found or no longer valid")
	ErrInvitationExists   = errors.New("pending invitation already exists")
	ErrAlreadyMember      = errors.New("user is already a workspace member")
)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleEditor Role = "editor"
	RoleViewer Role = "viewer"
)

type Workspace struct {
	ID        string
	Name      string
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Member struct {
	WorkspaceID string
	UserID      string
	DisplayName string
	Role        Role
	JoinedAt    time.Time
}

type Invitation struct {
	ID          string
	WorkspaceID string
	Email       string
	InvitedBy   string
	Role        Role
	TokenHash   []byte
	ExpiresAt   time.Time
	AcceptedAt  *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
}

type CreatedInvitation struct {
	Invitation Invitation
	Token      string
}
