package documents

import (
	"errors"
	"time"
)

var (
	ErrNotFound       = errors.New("document not found")
	ErrForbidden      = errors.New("insufficient workspace permissions")
	ErrConflict       = errors.New("document version conflict")
	ErrInvalidInput   = errors.New("invalid document input")
	ErrInvalidID      = errors.New("invalid document or workspace ID")
	ErrInvalidVersion = errors.New("invalid document version")
)

type Document struct {
	ID          string
	WorkspaceID string
	Title       string
	Content     string
	Version     int
	CreatedBy   *string
	UpdatedBy   *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
