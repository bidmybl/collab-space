package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestJWTManager_GenerateAndValidate(t *testing.T) {
	manager, err := NewJWTManager(testSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("create JWT manager: %v", err)
	}

	token, err := manager.Generate("user-123")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	userID, err := manager.Validate(token)
	if err != nil {
		t.Fatalf("validate token: %v", err)
	}

	if userID != "user-123" {
		t.Fatalf("expected user ID user-123, got %q", userID)
	}
}

func TestJWTManager_ValidateInvalidToken(t *testing.T) {
	manager, err := NewJWTManager(testSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("create JWT manager: %v", err)
	}

	_, err = manager.Validate("not-a-jwt")

	if err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestJWTManager_ValidateExpiredToken(t *testing.T) {
	manager, err := NewJWTManager(testSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("create JWT manager: %v", err)
	}

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   "user-123",
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	expiredToken, err := token.SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign expired token: %v", err)
	}

	_, err = manager.Validate(expiredToken)

	if err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestJWTManager_RejectsWrongSecret(t *testing.T) {
	manager, err := NewJWTManager(testSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("create JWT manager: %v", err)
	}

	token, err := manager.Generate("user-123")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	otherManager, err := NewJWTManager(
		"abcdef0123456789abcdef0123456789",
		15*time.Minute,
	)
	if err != nil {
		t.Fatalf("create second JWT manager: %v", err)
	}

	_, err = otherManager.Validate(token)

	if err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestNewJWTManager_InvalidConfig(t *testing.T) {
	tests := []struct {
		name   string
		secret string
		ttl    time.Duration
	}{
		{
			name:   "short secret",
			secret: "short",
			ttl:    15 * time.Minute,
		},
		{
			name:   "zero ttl",
			secret: testSecret,
			ttl:    0,
		},
		{
			name:   "negative ttl",
			secret: testSecret,
			ttl:    -time.Minute,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewJWTManager(tt.secret, tt.ttl)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestJWTManager_GenerateEmptyUserID(t *testing.T) {
	manager, err := NewJWTManager(testSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("create JWT manager: %v", err)
	}

	_, err = manager.Generate("")
	if err == nil {
		t.Fatal("expected error for empty user ID")
	}
}
