package workspaces

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

type repository interface {
	Create(ctx context.Context, name, createdBy string) (Workspace, error)
	ListByUser(ctx context.Context, userID string) ([]Workspace, error)
	ListMembers(ctx context.Context, workspaceID, requesterID string) ([]Member, error)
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
