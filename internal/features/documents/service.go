package documents

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

type repository interface {
	Create(context.Context, string, string, string, string) (Document, error)
	ListByWorkspace(context.Context, string, string) ([]Document, error)
	Get(context.Context, string, string, string) (Document, error)
	Update(context.Context, string, string, string, string, string, int) (Document, error)
	Delete(context.Context, string, string, string, int) error
}

type Service struct{ repo repository }

func NewService(repo repository) *Service { return &Service{repo: repo} }

func (s *Service) Create(ctx context.Context, workspaceID, userID, title, content string) (Document, error) {
	if !validUUID(workspaceID) || !validUUID(userID) {
		return Document{}, ErrInvalidID
	}
	title = strings.TrimSpace(title)
	if n := utf8.RuneCountInString(title); n == 0 || n > 200 {
		return Document{}, ErrInvalidInput
	}
	doc, err := s.repo.Create(ctx, workspaceID, userID, title, content)
	if err != nil {
		return Document{}, fmt.Errorf("create document: %w", err)
	}
	return doc, nil
}

func (s *Service) ListByWorkspace(ctx context.Context, workspaceID, userID string) ([]Document, error) {
	if !validUUID(workspaceID) || !validUUID(userID) {
		return nil, ErrInvalidID
	}
	docs, err := s.repo.ListByWorkspace(ctx, workspaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("list workspace documents: %w", err)
	}
	return docs, nil
}

func (s *Service) Get(ctx context.Context, workspaceID, documentID, userID string) (Document, error) {
	if !validUUID(workspaceID) || !validUUID(documentID) || !validUUID(userID) {
		return Document{}, ErrInvalidID
	}
	doc, err := s.repo.Get(ctx, workspaceID, documentID, userID)
	if err != nil {
		return Document{}, fmt.Errorf("get document: %w", err)
	}
	return doc, nil
}

func (s *Service) Update(ctx context.Context, workspaceID, documentID, userID, title, content string, expectedVersion int) (Document, error) {
	if !validUUID(workspaceID) || !validUUID(documentID) || !validUUID(userID) {
		return Document{}, ErrInvalidID
	}
	title = strings.TrimSpace(title)
	if n := utf8.RuneCountInString(title); n == 0 || n > 200 {
		return Document{}, ErrInvalidInput
	}
	if expectedVersion < 1 {
		return Document{}, ErrInvalidVersion
	}
	doc, err := s.repo.Update(ctx, workspaceID, documentID, userID, title, content, expectedVersion)
	if err != nil {
		return Document{}, fmt.Errorf("update document: %w", err)
	}
	return doc, nil
}

func (s *Service) Delete(ctx context.Context, workspaceID, documentID, userID string, expectedVersion int) error {
	if !validUUID(workspaceID) || !validUUID(documentID) || !validUUID(userID) {
		return ErrInvalidID
	}
	if expectedVersion < 1 {
		return ErrInvalidVersion
	}
	if err := s.repo.Delete(ctx, workspaceID, documentID, userID, expectedVersion); err != nil {
		return fmt.Errorf("delete document: %w", err)
	}
	return nil
}

func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for _, p := range []int{8, 13, 18, 23} {
		if value[p] != '-' {
			return false
		}
	}
	_, err := hex.DecodeString(strings.ReplaceAll(value, "-", ""))
	return err == nil
}
