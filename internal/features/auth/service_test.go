package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

type fakeRefreshTokenRepository struct {
	createFunc func(
		context.Context,
		string,
		string,
		[]byte,
		time.Time,
	) (RefreshToken, error)

	rotateFunc func(
		context.Context,
		[]byte,
		[]byte,
		time.Time,
	) (RefreshToken, error)

	revokeFamilyFunc func(context.Context, []byte) error
}

func (f *fakeRefreshTokenRepository) Create(
	ctx context.Context,
	userID string,
	familyID string,
	tokenHash []byte,
	expiresAt time.Time,
) (RefreshToken, error) {
	return f.createFunc(ctx, userID, familyID, tokenHash, expiresAt)
}

func (f *fakeRefreshTokenRepository) Rotate(
	ctx context.Context,
	oldTokenHash []byte,
	newTokenHash []byte,
	newExpiresAt time.Time,
) (RefreshToken, error) {
	return f.rotateFunc(ctx, oldTokenHash, newTokenHash, newExpiresAt)
}

func (f *fakeRefreshTokenRepository) RevokeFamily(
	ctx context.Context,
	tokenHash []byte,
) error {
	return f.revokeFamilyFunc(ctx, tokenHash)
}

type fakeAccessTokenManager struct {
	generateFunc func(string) (string, error)
}

func (f fakeAccessTokenManager) Generate(userID string) (string, error) {
	return f.generateFunc(userID)
}

func TestNewService(t *testing.T) {
	tokenManager := fakeAccessTokenManager{
		generateFunc: func(string) (string, error) {
			return "access-token", nil
		},
	}

	repo := &fakeRefreshTokenRepository{}

	tests := []struct {
		name         string
		repo         refreshTokenRepository
		tokenManager accessTokenManager
		refreshTTL   time.Duration
		wantErr      bool
	}{
		{
			name:         "valid dependencies",
			repo:         repo,
			tokenManager: tokenManager,
			refreshTTL:   30 * 24 * time.Hour,
		},
		{
			name:         "nil repository",
			tokenManager: tokenManager,
			refreshTTL:   30 * 24 * time.Hour,
			wantErr:      true,
		},
		{
			name:       "nil token manager",
			repo:       repo,
			refreshTTL: 30 * 24 * time.Hour,
			wantErr:    true,
		},
		{
			name:         "non-positive TTL",
			repo:         repo,
			tokenManager: tokenManager,
			refreshTTL:   0,
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewService(tt.repo, tt.tokenManager, tt.refreshTTL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewService() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestService_Issue(t *testing.T) {
	var (
		gotUserID   string
		gotFamilyID string
		gotHash     []byte
		gotExpiry   time.Time
	)

	repo := &fakeRefreshTokenRepository{
		createFunc: func(
			_ context.Context,
			userID string,
			familyID string,
			tokenHash []byte,
			expiresAt time.Time,
		) (RefreshToken, error) {
			gotUserID = userID
			gotFamilyID = familyID
			gotHash = append([]byte(nil), tokenHash...)
			gotExpiry = expiresAt

			return RefreshToken{
				UserID:   userID,
				FamilyID: familyID,
			}, nil
		},
	}

	tokenManager := fakeAccessTokenManager{
		generateFunc: func(userID string) (string, error) {
			if userID != "user-123" {
				t.Errorf("unexpected user ID: %q", userID)
			}
			return "access-token", nil
		},
	}

	service, err := NewService(repo, tokenManager, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	pair, err := service.Issue(context.Background(), "user-123")
	if err != nil {
		t.Fatalf("issue token pair: %v", err)
	}

	if pair.AccessToken != "access-token" {
		t.Errorf("access token = %q, want access-token", pair.AccessToken)
	}

	if pair.TokenType != "Bearer" {
		t.Errorf("token type = %q, want Bearer", pair.TokenType)
	}

	if pair.RefreshToken == "" {
		t.Fatal("expected refresh token to be generated")
	}

	if gotUserID != "user-123" {
		t.Errorf("stored user ID = %q, want user-123", gotUserID)
	}

	if len(gotHash) != sha256.Size {
		t.Fatalf("stored hash length = %d, want %d", len(gotHash), sha256.Size)
	}

	rawBytes, err := base64.RawURLEncoding.DecodeString(pair.RefreshToken)
	if err != nil {
		t.Fatalf("decode refresh token: %v", err)
	}

	expectedHash := sha256.Sum256(rawBytes)
	if !bytes.Equal(gotHash, expectedHash[:]) {
		t.Fatal("repository received an incorrect refresh token hash")
	}

	if gotFamilyID == "" {
		t.Fatal("expected family ID to be generated")
	}

	if !gotExpiry.After(time.Now()) {
		t.Fatal("expected refresh token expiry to be in the future")
	}
}

func TestService_Issue_EmptyUserID(t *testing.T) {
	service, err := NewService(
		&fakeRefreshTokenRepository{},
		fakeAccessTokenManager{},
		30*24*time.Hour,
	)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	_, err = service.Issue(context.Background(), "")
	if err == nil {
		t.Fatal("expected an error for empty user ID")
	}
}

func TestService_Refresh(t *testing.T) {
	oldTokenBytes := bytes.Repeat([]byte{1}, refreshTokenEntropy)
	oldRawToken := base64.RawURLEncoding.EncodeToString(oldTokenBytes)
	oldHash := sha256.Sum256(oldTokenBytes)

	var (
		gotOldHash []byte
		gotNewHash []byte
	)

	repo := &fakeRefreshTokenRepository{
		rotateFunc: func(
			_ context.Context,
			oldTokenHash []byte,
			newTokenHash []byte,
			expiresAt time.Time,
		) (RefreshToken, error) {
			gotOldHash = append([]byte(nil), oldTokenHash...)
			gotNewHash = append([]byte(nil), newTokenHash...)

			if !expiresAt.After(time.Now()) {
				t.Error("expected new token expiry to be in the future")
			}

			return RefreshToken{
				UserID:   "user-123",
				FamilyID: "test-family",
			}, nil
		},
	}

	tokenManager := fakeAccessTokenManager{
		generateFunc: func(userID string) (string, error) {
			if userID != "user-123" {
				t.Errorf("unexpected user ID: %q", userID)
			}
			return "new-access-token", nil
		},
	}

	service, err := NewService(repo, tokenManager, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	pair, err := service.Refresh(context.Background(), oldRawToken)
	if err != nil {
		t.Fatalf("refresh token: %v", err)
	}

	if pair.AccessToken != "new-access-token" {
		t.Errorf("access token = %q, want new-access-token", pair.AccessToken)
	}

	if pair.RefreshToken == "" || pair.RefreshToken == oldRawToken {
		t.Fatal("expected a new refresh token")
	}

	if !bytes.Equal(gotOldHash, oldHash[:]) {
		t.Fatal("repository received an incorrect old token hash")
	}

	if len(gotNewHash) != sha256.Size {
		t.Fatalf("new hash length = %d, want %d", len(gotNewHash), sha256.Size)
	}

	newTokenBytes, err := base64.RawURLEncoding.DecodeString(pair.RefreshToken)
	if err != nil {
		t.Fatalf("decode new refresh token: %v", err)
	}

	expectedNewHash := sha256.Sum256(newTokenBytes)
	if !bytes.Equal(gotNewHash, expectedNewHash[:]) {
		t.Fatal("repository received an incorrect new token hash")
	}
}

func TestService_Refresh_InvalidToken(t *testing.T) {
	repo := &fakeRefreshTokenRepository{
		rotateFunc: func(
			context.Context,
			[]byte,
			[]byte,
			time.Time,
		) (RefreshToken, error) {
			t.Fatal("repository must not be called for an invalid token")
			return RefreshToken{}, nil
		},
	}

	service, err := NewService(
		repo,
		fakeAccessTokenManager{},
		30*24*time.Hour,
	)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	_, err = service.Refresh(context.Background(), "not-a-valid-token")
	if !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("error = %v, want ErrInvalidRefreshToken", err)
	}
}

func TestService_Refresh_RepositoryError(t *testing.T) {
	expectedErr := ErrRefreshTokenReuse

	tokenBytes := bytes.Repeat([]byte{2}, refreshTokenEntropy)
	rawToken := base64.RawURLEncoding.EncodeToString(tokenBytes)

	repo := &fakeRefreshTokenRepository{
		rotateFunc: func(
			context.Context,
			[]byte,
			[]byte,
			time.Time,
		) (RefreshToken, error) {
			return RefreshToken{}, expectedErr
		},
	}

	service, err := NewService(
		repo,
		fakeAccessTokenManager{},
		30*24*time.Hour,
	)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	_, err = service.Refresh(context.Background(), rawToken)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("error = %v, want %v", err, expectedErr)
	}
}

func TestService_Revoke(t *testing.T) {
	tokenBytes := bytes.Repeat([]byte{3}, refreshTokenEntropy)
	rawToken := base64.RawURLEncoding.EncodeToString(tokenBytes)
	expectedHash := sha256.Sum256(tokenBytes)

	var gotHash []byte

	repo := &fakeRefreshTokenRepository{
		revokeFamilyFunc: func(
			_ context.Context,
			tokenHash []byte,
		) error {
			gotHash = append([]byte(nil), tokenHash...)
			return nil
		},
	}

	service, err := NewService(
		repo,
		fakeAccessTokenManager{},
		30*24*time.Hour,
	)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	if err := service.Revoke(context.Background(), rawToken); err != nil {
		t.Fatalf("revoke token: %v", err)
	}

	if !bytes.Equal(gotHash, expectedHash[:]) {
		t.Fatal("repository received an incorrect token hash")
	}
}

func TestService_Revoke_InvalidToken(t *testing.T) {
	repo := &fakeRefreshTokenRepository{
		revokeFamilyFunc: func(context.Context, []byte) error {
			t.Fatal("repository must not be called for an invalid token")
			return nil
		},
	}

	service, err := NewService(
		repo,
		fakeAccessTokenManager{},
		30*24*time.Hour,
	)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	err = service.Revoke(context.Background(), "invalid-token")
	if !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("error = %v, want ErrInvalidRefreshToken", err)
	}
}

func TestService_Refresh_AccessTokenGenerationFailure(t *testing.T) {
	oldTokenBytes := bytes.Repeat([]byte{4}, refreshTokenEntropy)
	oldRawToken := base64.RawURLEncoding.EncodeToString(oldTokenBytes)

	var (
		gotNewHash  []byte
		revokeCalls int
	)

	repo := &fakeRefreshTokenRepository{
		rotateFunc: func(
			_ context.Context,
			_ []byte,
			newTokenHash []byte,
			_ time.Time,
		) (RefreshToken, error) {
			gotNewHash = append([]byte(nil), newTokenHash...)

			return RefreshToken{
				UserID:   "user-123",
				FamilyID: "test-family",
			}, nil
		},
		revokeFamilyFunc: func(
			_ context.Context,
			tokenHash []byte,
		) error {
			revokeCalls++

			if !bytes.Equal(tokenHash, gotNewHash) {
				t.Error("expected the new refresh token hash to be revoked")
			}

			return nil
		},
	}

	tokenManager := fakeAccessTokenManager{
		generateFunc: func(string) (string, error) {
			return "", errors.New("signing failed")
		},
	}

	service, err := NewService(repo, tokenManager, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	_, err = service.Refresh(context.Background(), oldRawToken)
	if err == nil {
		t.Fatal("expected an access token generation error")
	}

	if revokeCalls != 1 {
		t.Fatalf("revoke calls = %d, want 1", revokeCalls)
	}
}
