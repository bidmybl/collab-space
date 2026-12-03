package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func newTestKeyPair(t *testing.T) ([]byte, []byte, *rsa.PrivateKey) {
	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}

	privateDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatalf("marshal private key: %v", err)
	}

	publicDER, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}

	privatePEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: privateDER,
	})

	publicPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicDER,
	})

	return privatePEM, publicPEM, privateKey
}

func newTestJWTManager(t *testing.T, ttl time.Duration) (*JWTManager, *rsa.PrivateKey) {
	t.Helper()

	privatePEM, publicPEM, privateKey := newTestKeyPair(t)

	manager, err := NewJWTManager(privatePEM, publicPEM, ttl)
	if err != nil {
		t.Fatalf("create JWT manager: %v", err)
	}

	return manager, privateKey
}

func TestJWTManager_GenerateAndValidate(t *testing.T) {
	manager, _ := newTestJWTManager(t, 15*time.Minute)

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
	manager, _ := newTestJWTManager(t, 15*time.Minute)

	_, err := manager.Validate("not-a-jwt")
	if err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestJWTManager_ValidateExpiredToken(t *testing.T) {
	manager, privateKey := newTestJWTManager(t, 15*time.Minute)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   "user-123",
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)

	expiredToken, err := token.SignedString(privateKey)
	if err != nil {
		t.Fatalf("sign expired token: %v", err)
	}

	_, err = manager.Validate(expiredToken)
	if err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestJWTManager_RejectsWrongKey(t *testing.T) {
	manager, _ := newTestJWTManager(t, 15*time.Minute)
	otherManager, _ := newTestJWTManager(t, 15*time.Minute)

	token, err := manager.Generate("user-123")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	_, err = otherManager.Validate(token)
	if err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestJWTManager_RejectsHS256(t *testing.T) {
	manager, _ := newTestJWTManager(t, 15*time.Minute)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   "user-123",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	hs256Token, err := token.SignedString([]byte("some-secret"))
	if err != nil {
		t.Fatalf("sign HS256 token: %v", err)
	}

	_, err = manager.Validate(hs256Token)
	if err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestNewJWTManager_InvalidConfig(t *testing.T) {
	privatePEM, publicPEM, _ := newTestKeyPair(t)

	tests := []struct {
		name          string
		privateKeyPEM []byte
		publicKeyPEM  []byte
		ttl           time.Duration
	}{
		{
			name:          "invalid private key",
			privateKeyPEM: []byte("invalid"),
			publicKeyPEM:  publicPEM,
			ttl:           time.Minute,
		},
		{
			name:          "invalid public key",
			privateKeyPEM: privatePEM,
			publicKeyPEM:  []byte("invalid"),
			ttl:           time.Minute,
		},
		{
			name:          "zero ttl",
			privateKeyPEM: privatePEM,
			publicKeyPEM:  publicPEM,
			ttl:           0,
		},
		{
			name:          "negative ttl",
			privateKeyPEM: privatePEM,
			publicKeyPEM:  publicPEM,
			ttl:           -time.Minute,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewJWTManager(tt.privateKeyPEM, tt.publicKeyPEM, tt.ttl)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestNewJWTManager_MismatchedKeys(t *testing.T) {
	privatePEM, _, _ := newTestKeyPair(t)
	_, otherPublicPEM, _ := newTestKeyPair(t)

	_, err := NewJWTManager(privatePEM, otherPublicPEM, time.Minute)
	if err == nil {
		t.Fatal("expected error for mismatched keys")
	}
}

func TestJWTManager_GenerateEmptyUserID(t *testing.T) {
	manager, _ := newTestJWTManager(t, 15*time.Minute)

	_, err := manager.Generate("")
	if err == nil {
		t.Fatal("expected error for empty user ID")
	}
}
