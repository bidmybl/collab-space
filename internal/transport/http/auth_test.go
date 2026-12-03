package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bidmybl/collab-space/internal/features/users"
)

type fakeUserAuthenticator struct {
	registerFunc func(context.Context, string, string, string) (users.User, error)
	loginFunc    func(context.Context, string, string) (users.User, error)
	getByIDFunc  func(context.Context, string) (users.User, error)
}

type fakeTokenManager struct {
	generateFunc func(string) (string, error)
	validateFunc func(string) (string, error)
}

func (f fakeTokenManager) Generate(userID string) (string, error) {
	return f.generateFunc(userID)
}

func (f fakeTokenManager) Validate(tokenString string) (string, error) {
	return f.validateFunc(tokenString)
}

func (f fakeUserAuthenticator) Register(
	ctx context.Context,
	email, password, displayName string,
) (users.User, error) {
	return f.registerFunc(ctx, email, password, displayName)
}

func (f fakeUserAuthenticator) Login(
	ctx context.Context,
	email, password string,
) (users.User, error) {
	return f.loginFunc(ctx, email, password)
}

func (f fakeUserAuthenticator) GetByID(
	ctx context.Context,
	id string,
) (users.User, error) {
	return f.getByIDFunc(ctx, id)
}

func TestRegister(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		registerFn func(context.Context, string, string, string) (users.User, error)
		wantStatus int
	}{
		{
			name: "successful registration",
			body: `{"email":"alice@example.com","password":"correct-password","display_name":"Alice"}`,
			registerFn: func(
				_ context.Context,
				email, password, displayName string,
			) (users.User, error) {
				if email != "alice@example.com" {
					t.Errorf("unexpected email: %q", email)
				}
				if password != "correct-password" {
					t.Errorf("unexpected password")
				}
				if displayName != "Alice" {
					t.Errorf("unexpected display name: %q", displayName)
				}

				return users.User{
					ID:           "user-123",
					Email:        email,
					PasswordHash: "must-not-be-exposed",
					DisplayName:  displayName,
					CreatedAt:    time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC),
					UpdatedAt:    time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC),
				}, nil
			},
			wantStatus: http.StatusCreated,
		},
		{
			name: "invalid email",
			body: `{"email":"invalid","password":"correct-password","display_name":"Alice"}`,
			registerFn: func(
				context.Context,
				string, string, string,
			) (users.User, error) {
				return users.User{}, users.ErrInvalidEmail
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "duplicate email",
			body: `{"email":"alice@example.com","password":"correct-password","display_name":"Alice"}`,
			registerFn: func(
				context.Context,
				string, string, string,
			) (users.User, error) {
				return users.User{}, users.ErrEmailAlreadyExists
			},
			wantStatus: http.StatusConflict,
		},
		{
			name: "internal error",
			body: `{"email":"alice@example.com","password":"correct-password","display_name":"Alice"}`,
			registerFn: func(
				context.Context,
				string, string, string,
			) (users.User, error) {
				return users.User{}, errors.New("database connection lost")
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "invalid JSON",
			body:       `{"email":`,
			registerFn: nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "unknown JSON field",
			body:       `{"email":"alice@example.com","password":"correct-password","display_name":"Alice","admin":true}`,
			registerFn: nil,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var registrar userAuthenticator

			if tt.registerFn != nil {
				registrar = fakeUserAuthenticator{
					registerFunc: tt.registerFn,
				}
			}

			server := newServer(
				":8080",
				fakeDatabase{},
				fakeRedis{},
				registrar,
				nil,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/auth/register",
				strings.NewReader(tt.body),
			)
			rec := httptest.NewRecorder()

			server.server.Handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s",
					rec.Code, tt.wantStatus, rec.Body.String())
			}

			if tt.name == "successful registration" {
				var response map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				if _, exists := response["password_hash"]; exists {
					t.Fatal("response must not contain password_hash")
				}
				if _, exists := response["password"]; exists {
					t.Fatal("response must not contain password")
				}
				if response["id"] != "user-123" {
					t.Fatalf("unexpected response ID: %v", response["id"])
				}
			}
		})
	}
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		loginFn    func(context.Context, string, string) (users.User, error)
		tokenFn    func(string) (string, error)
		wantStatus int
	}{
		{
			name: "successful login",
			body: `{"email":"alice@example.com","password":"correct-password"}`,
			loginFn: func(
				_ context.Context,
				email, password string,
			) (users.User, error) {
				if email != "alice@example.com" {
					t.Errorf("unexpected email: %q", email)
				}
				if password != "correct-password" {
					t.Errorf("unexpected password")
				}

				return users.User{
					ID:    "user-123",
					Email: email,
				}, nil
			},
			tokenFn: func(userID string) (string, error) {
				if userID != "user-123" {
					t.Errorf("unexpected user ID: %q", userID)
				}
				return "test-access-token", nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "invalid credentials",
			body: `{"email":"alice@example.com","password":"wrong-password"}`,
			loginFn: func(
				context.Context,
				string, string,
			) (users.User, error) {
				return users.User{}, users.ErrInvalidCredentials
			},
			tokenFn: func(string) (string, error) {
				t.Fatal("token must not be generated")
				return "", nil
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid JSON",
			body:       `{"email":`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "unknown JSON field",
			body:       `{"email":"alice@example.com","password":"password","admin":true}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var userService userAuthenticator

			if tt.loginFn != nil {
				userService = fakeUserAuthenticator{
					loginFunc: tt.loginFn,
				}
			}

			var tokenGenerator tokenManager
			if tt.tokenFn != nil {
				tokenGenerator = fakeTokenManager{
					generateFunc: tt.tokenFn,
				}
			}

			server := newServer(
				":8080",
				fakeDatabase{},
				fakeRedis{},
				userService,
				tokenGenerator,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/auth/login",
				strings.NewReader(tt.body),
			)
			rec := httptest.NewRecorder()

			server.server.Handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf(
					"status = %d, want %d; body = %s",
					rec.Code,
					tt.wantStatus,
					rec.Body.String(),
				)
			}

			if tt.name == "successful login" {
				var response loginResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				if response.AccessToken != "test-access-token" {
					t.Errorf("unexpected access token: %q", response.AccessToken)
				}
				if response.TokenType != "Bearer" {
					t.Errorf("unexpected token type: %q", response.TokenType)
				}
			}
		})
	}
}
