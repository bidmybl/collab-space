package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

const refreshTokenEntropy = 32

var ErrInvalidRefreshTTL = errors.New("refresh token TTL must be positive")

type refreshTokenRepository interface {
	Create(
		ctx context.Context,
		userID string,
		familyID string,
		tokenHash []byte,
		expiresAt time.Time,
	) (RefreshToken, error)

	Rotate(
		ctx context.Context,
		oldTokenHash []byte,
		newTokenHash []byte,
		newExpiresAt time.Time,
	) (RefreshToken, error)

	RevokeFamily(ctx context.Context, tokenHash []byte) error
}

type accessTokenManager interface {
	Generate(userID string) (string, error)
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
}

type Service struct {
	repo         refreshTokenRepository
	tokenManager accessTokenManager
	refreshTTL   time.Duration
}

func NewService(
	repo refreshTokenRepository,
	tokenManager accessTokenManager,
	refreshTTL time.Duration,
) (*Service, error) {
	if repo == nil {
		return nil, errors.New("refresh token repository is required")
	}

	if tokenManager == nil {
		return nil, errors.New("access token manager is required")
	}

	if refreshTTL <= 0 {
		return nil, ErrInvalidRefreshTTL
	}

	return &Service{
		repo:         repo,
		tokenManager: tokenManager,
		refreshTTL:   refreshTTL,
	}, nil
}

func (s *Service) Issue(
	ctx context.Context,
	userID string,
) (TokenPair, error) {
	if userID == "" {
		return TokenPair{}, errors.New("user ID is required")
	}

	rawToken, tokenHash, err := generateRefreshToken()
	if err != nil {
		return TokenPair{}, fmt.Errorf("generate refresh token: %w", err)
	}

	familyID, err := generateUUID()
	if err != nil {
		return TokenPair{}, fmt.Errorf("generate refresh token family ID: %w", err)
	}

	accessToken, err := s.tokenManager.Generate(userID)
	if err != nil {
		return TokenPair{}, fmt.Errorf("generate access token: %w", err)
	}

	_, err = s.repo.Create(
		ctx,
		userID,
		familyID,
		tokenHash,
		time.Now().Add(s.refreshTTL),
	)
	if err != nil {
		return TokenPair{}, fmt.Errorf("store refresh token: %w", err)
	}

	return TokenPair{
		AccessToken:  accessToken,
		RefreshToken: rawToken,
		TokenType:    "Bearer",
	}, nil
}

func (s *Service) Refresh(
	ctx context.Context,
	rawToken string,
) (TokenPair, error) {
	oldTokenHash, err := hashRefreshToken(rawToken)
	if err != nil {
		return TokenPair{}, ErrInvalidRefreshToken
	}

	newRawToken, newTokenHash, err := generateRefreshToken()
	if err != nil {
		return TokenPair{}, fmt.Errorf("generate rotated refresh token: %w", err)
	}

	newRefreshToken, err := s.repo.Rotate(
		ctx,
		oldTokenHash,
		newTokenHash,
		time.Now().Add(s.refreshTTL),
	)
	if err != nil {
		return TokenPair{}, err
	}

	accessToken, err := s.tokenManager.Generate(newRefreshToken.UserID)
	if err != nil {
		generateErr := fmt.Errorf("generate access token after refresh: %w", err)

		if revokeErr := s.repo.RevokeFamily(ctx, newTokenHash); revokeErr != nil {
			return TokenPair{}, errors.Join(
				generateErr,
				fmt.Errorf("revoke refresh token family after failed rotation: %w", revokeErr),
			)
		}

		return TokenPair{}, generateErr
	}

	return TokenPair{
		AccessToken:  accessToken,
		RefreshToken: newRawToken,
		TokenType:    "Bearer",
	}, nil
}

func (s *Service) Revoke(
	ctx context.Context,
	rawToken string,
) error {
	tokenHash, err := hashRefreshToken(rawToken)
	if err != nil {
		return ErrInvalidRefreshToken
	}

	if err := s.repo.RevokeFamily(ctx, tokenHash); err != nil {
		return fmt.Errorf("revoke refresh token family: %w", err)
	}

	return nil
}

func generateRefreshToken() (string, []byte, error) {
	randomBytes := make([]byte, refreshTokenEntropy)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", nil, fmt.Errorf("read random bytes: %w", err)
	}

	rawToken := base64.RawURLEncoding.EncodeToString(randomBytes)
	hash := sha256.Sum256(randomBytes)

	return rawToken, hash[:], nil
}

func hashRefreshToken(rawToken string) ([]byte, error) {
	if rawToken == "" {
		return nil, ErrInvalidRefreshToken
	}

	tokenBytes, err := base64.RawURLEncoding.DecodeString(rawToken)
	if err != nil || len(tokenBytes) != refreshTokenEntropy {
		return nil, ErrInvalidRefreshToken
	}

	hash := sha256.Sum256(tokenBytes)
	return hash[:], nil
}

func generateUUID() (string, error) {
	var id [16]byte

	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}

	// RFC 4122 version 4 UUID.
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		id[0:4],
		id[4:6],
		id[6:8],
		id[8:10],
		id[10:16],
	), nil
}
