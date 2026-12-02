package users

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidEmail       = errors.New("invalid email")
	ErrInvalidPassword    = errors.New("invalid password")
	ErrInvalidDisplayName = errors.New("invalid display name")
)

type userRepository interface {
	Create(ctx context.Context, email, passwordHash, displayName string) (User, error)
	GetByID(ctx context.Context, id string) (User, error)
	GetByEmail(ctx context.Context, email string) (User, error)
}

type Service struct {
	repo userRepository
}

func NewService(repo userRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Register(
	ctx context.Context,
	email string,
	password string,
	displayName string,
) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	displayName = strings.TrimSpace(displayName)

	if err := validateEmail(email); err != nil {
		return User{}, err
	}

	if err := validatePassword(password); err != nil {
		return User{}, err
	}

	if err := validateDisplayName(displayName); err != nil {
		return User{}, err
	}

	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}

	user, err := s.repo.Create(
		ctx,
		email,
		string(passwordHash),
		displayName,
	)
	if err != nil {
		return User{}, fmt.Errorf("register user: %w", err)
	}

	user.PasswordHash = ""
	return user, nil
}

func validateEmail(email string) error {
	if email == "" {
		return ErrInvalidEmail
	}

	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return ErrInvalidEmail
	}

	return nil
}

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < 8 {
		return ErrInvalidPassword
	}

	if len([]byte(password)) > 72 {
		return ErrInvalidPassword
	}

	return nil
}

func validateDisplayName(displayName string) error {
	length := utf8.RuneCountInString(displayName)
	if length == 0 || length > 80 {
		return ErrInvalidDisplayName
	}

	return nil
}
