package csrf

import "testing"

func TestManagerSignsTokensForContext(t *testing.T) {
	manager, err := NewManager("01234567890123456789012345678901")
	if err != nil {
		t.Fatalf("create manager: %v", err)
	}
	contextID, err := manager.NewContext()
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	token, err := manager.Generate(contextID)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	if !manager.Validate(token, contextID) {
		t.Fatal("generated token did not validate for its context")
	}
	otherContext, err := manager.NewContext()
	if err != nil {
		t.Fatalf("create other context: %v", err)
	}
	if manager.Validate(token, otherContext) {
		t.Fatal("token validated for a different context")
	}
	if manager.Validate(token+"x", contextID) {
		t.Fatal("modified token validated")
	}
}

func TestNewManagerRejectsShortSecret(t *testing.T) {
	if _, err := NewManager("short"); err == nil {
		t.Fatal("expected short secret to be rejected")
	}
}
