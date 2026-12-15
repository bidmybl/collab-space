package workspaces

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

type repository interface {
	Create(ctx context.Context, name, createdBy string) (Workspace, error)
	ListByUser(ctx context.Context, userID string) ([]Workspace, error)
	Get(ctx context.Context, workspaceID, requesterID string) (Workspace, error)
	Update(ctx context.Context, workspaceID, name, requesterID string) (Workspace, error)
	Delete(ctx context.Context, workspaceID, requesterID string) error
	ListMembers(ctx context.Context, workspaceID, requesterID string) ([]Member, error)
	CreateInvitation(ctx context.Context, invitation Invitation) (Invitation, error)
	AcceptInvitation(ctx context.Context, tokenHash []byte, userID string) error
	RevokeInvitation(ctx context.Context, workspaceID, invitationID, requesterID string) error
	UpdateMemberRole(ctx context.Context, workspaceID, memberID, requesterID string, role Role) error
	RemoveMember(ctx context.Context, workspaceID, memberID, requesterID string) error
}
type Service struct {
	repo repository
}

func NewService(repo repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(
	ctx context.Context,
	name string,
	createdBy string,
) (Workspace, error) {
	name = strings.TrimSpace(name)

	if err := validateName(name); err != nil {
		return Workspace{}, err
	}

	if strings.TrimSpace(createdBy) == "" {
		return Workspace{}, ErrInvalidUserID
	}

	workspace, err := s.repo.Create(ctx, name, createdBy)
	if err != nil {
		return Workspace{}, fmt.Errorf("create workspace: %w", err)
	}

	return workspace, nil
}

func validateName(name string) error {
	length := utf8.RuneCountInString(name)

	if length == 0 || length > 100 {
		return ErrInvalidName
	}

	return nil
}
func (s *Service) ListByUser(
	ctx context.Context,
	userID string,
) ([]Workspace, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, ErrInvalidUserID
	}

	workspaces, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}

	return workspaces, nil
}

func (s *Service) Get(ctx context.Context, workspaceID, requesterID string) (Workspace, error) {
	if !isUUID(workspaceID) {
		return Workspace{}, ErrInvalidWorkspaceID
	}
	if !isUUID(requesterID) {
		return Workspace{}, ErrInvalidUserID
	}

	workspace, err := s.repo.Get(ctx, workspaceID, requesterID)
	if err != nil {
		return Workspace{}, fmt.Errorf("get workspace: %w", err)
	}
	return workspace, nil
}

func (s *Service) Update(ctx context.Context, workspaceID, name, requesterID string) (Workspace, error) {
	if !isUUID(workspaceID) {
		return Workspace{}, ErrInvalidWorkspaceID
	}
	if !isUUID(requesterID) {
		return Workspace{}, ErrInvalidUserID
	}
	name = strings.TrimSpace(name)
	if err := validateName(name); err != nil {
		return Workspace{}, err
	}

	workspace, err := s.repo.Update(ctx, workspaceID, name, requesterID)
	if err != nil {
		return Workspace{}, fmt.Errorf("update workspace: %w", err)
	}
	return workspace, nil
}

func (s *Service) Delete(ctx context.Context, workspaceID, requesterID string) error {
	if !isUUID(workspaceID) {
		return ErrInvalidWorkspaceID
	}
	if !isUUID(requesterID) {
		return ErrInvalidUserID
	}
	if err := s.repo.Delete(ctx, workspaceID, requesterID); err != nil {
		return fmt.Errorf("delete workspace: %w", err)
	}
	return nil
}

func isUUID(value string) bool {
	if len(value) != 36 {
		return false
	}

	for _, position := range []int{8, 13, 18, 23} {
		if value[position] != '-' {
			return false
		}
	}

	compact := strings.ReplaceAll(value, "-", "")

	_, err := hex.DecodeString(compact)
	return err == nil
}

func (s *Service) ListMembers(
	ctx context.Context,
	workspaceID string,
	requesterID string,
) ([]Member, error) {
	if !isUUID(workspaceID) {
		return nil, ErrInvalidWorkspaceID
	}

	if strings.TrimSpace(requesterID) == "" {
		return nil, ErrInvalidUserID
	}

	members, err := s.repo.ListMembers(ctx, workspaceID, requesterID)
	if err != nil {
		return nil, fmt.Errorf("list workspace members: %w", err)
	}

	return members, nil
}

func (s *Service) CreateInvitation(
	ctx context.Context,
	workspaceID, email string,
	invitedBy string,
	role Role,
) (CreatedInvitation, error) {
	if !isUUID(workspaceID) {
		return CreatedInvitation{}, ErrInvalidWorkspaceID
	}
	if !isUUID(invitedBy) {
		return CreatedInvitation{}, ErrInvalidUserID
	}
	email = strings.ToLower(strings.TrimSpace(email))
	parsed, err := mail.ParseAddress(email)
	if email == "" || err != nil || parsed.Address != email || len(email) > 255 {
		return CreatedInvitation{}, ErrInvalidEmail
	}
	if role != RoleAdmin && role != RoleEditor && role != RoleViewer {
		return CreatedInvitation{}, ErrInvalidRole
	}

	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		return CreatedInvitation{}, fmt.Errorf("generate invitation token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(rawToken)
	tokenHash := sha256.Sum256([]byte(token))
	invitation, err := s.repo.CreateInvitation(ctx, Invitation{
		WorkspaceID: workspaceID,
		Email:       email,
		InvitedBy:   invitedBy,
		Role:        role,
		TokenHash:   tokenHash[:],
		ExpiresAt:   time.Now().UTC().Add(7 * 24 * time.Hour),
	})
	if err != nil {
		return CreatedInvitation{}, fmt.Errorf("create workspace invitation: %w", err)
	}
	return CreatedInvitation{Invitation: invitation, Token: token}, nil
}

func (s *Service) AcceptInvitation(ctx context.Context, token, userID string) error {
	if strings.TrimSpace(token) == "" {
		return ErrInvitationNotFound
	}
	if !isUUID(userID) {
		return ErrInvalidUserID
	}
	tokenHash := sha256.Sum256([]byte(token))
	if err := s.repo.AcceptInvitation(ctx, tokenHash[:], userID); err != nil {
		return fmt.Errorf("accept workspace invitation: %w", err)
	}
	return nil
}

func (s *Service) RevokeInvitation(ctx context.Context, workspaceID, invitationID, requesterID string) error {
	if !isUUID(workspaceID) || !isUUID(invitationID) {
		return ErrInvalidWorkspaceID
	}
	if !isUUID(requesterID) {
		return ErrInvalidUserID
	}
	if err := s.repo.RevokeInvitation(ctx, workspaceID, invitationID, requesterID); err != nil {
		return fmt.Errorf("revoke workspace invitation: %w", err)
	}
	return nil
}

func (s *Service) UpdateMemberRole(ctx context.Context, workspaceID, memberID, requesterID string, role Role) error {
	if !isUUID(workspaceID) {
		return ErrInvalidWorkspaceID
	}
	if !isUUID(memberID) || !isUUID(requesterID) {
		return ErrInvalidUserID
	}
	if role != RoleAdmin && role != RoleEditor && role != RoleViewer {
		return ErrInvalidRole
	}
	if err := s.repo.UpdateMemberRole(ctx, workspaceID, memberID, requesterID, role); err != nil {
		return fmt.Errorf("update workspace member role: %w", err)
	}
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, workspaceID, memberID, requesterID string) error {
	if !isUUID(workspaceID) {
		return ErrInvalidWorkspaceID
	}
	if !isUUID(memberID) || !isUUID(requesterID) {
		return ErrInvalidUserID
	}
	if err := s.repo.RemoveMember(ctx, workspaceID, memberID, requesterID); err != nil {
		return fmt.Errorf("remove workspace member: %w", err)
	}
	return nil
}
