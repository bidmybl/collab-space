package documents

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct {
	create func(context.Context, string, string, string, string) (Document, error)
	update func(context.Context, string, string, string, string, string, int) (Document, error)
}

func (f fakeRepository) Create(ctx context.Context, workspaceID, userID, title, content string) (Document, error) {
	return f.create(ctx, workspaceID, userID, title, content)
}
func (fakeRepository) ListByWorkspace(context.Context, string, string) ([]Document, error) {
	return nil, nil
}
func (fakeRepository) Get(context.Context, string, string, string) (Document, error) {
	return Document{}, nil
}
func (f fakeRepository) Update(ctx context.Context, workspaceID, documentID, userID, title, content string, version int) (Document, error) {
	return f.update(ctx, workspaceID, documentID, userID, title, content, version)
}
func (fakeRepository) Delete(context.Context, string, string, string, int) error { return nil }

func TestServiceCreateValidatesAndTrimsTitle(t *testing.T) {
	const workspaceID = "550e8400-e29b-41d4-a716-446655440000"
	const userID = "550e8400-e29b-41d4-a716-446655440001"
	repo := fakeRepository{create: func(_ context.Context, _, _, title, _ string) (Document, error) {
		if title != "Plan" {
			t.Errorf("title=%q, want Plan", title)
		}
		return Document{Title: title, Version: 1}, nil
	}}
	doc, err := NewService(repo).Create(context.Background(), workspaceID, userID, " Plan ", "content")
	if err != nil || doc.Version != 1 {
		t.Fatalf("create: doc=%+v err=%v", doc, err)
	}
}

func TestServiceUpdateRejectsInvalidVersion(t *testing.T) {
	repo := fakeRepository{update: func(context.Context, string, string, string, string, string, int) (Document, error) {
		t.Fatal("repository should not be called")
		return Document{}, nil
	}}
	_, err := NewService(repo).Update(context.Background(), "550e8400-e29b-41d4-a716-446655440000", "550e8400-e29b-41d4-a716-446655440001", "550e8400-e29b-41d4-a716-446655440002", "Title", "", 0)
	if !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("error=%v, want ErrInvalidVersion", err)
	}
}
