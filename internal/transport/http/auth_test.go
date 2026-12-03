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

	featureauth "github.com/bidmybl/collab-space/internal/features/auth"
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

type fakeAuthenticator struct {
	issueFunc   func(context.Context, string) (featureauth.TokenPair, error)
	refreshFunc func(context.Context, string) (featureauth.TokenPair, error)
	revokeFunc  func(context.Context, string) error
}

func (f fakeAuthenticator) Issue(
	ctx context.Context,
	userID string,
) (featureauth.TokenPair, error) {
	return f.issueFunc(ctx, userID)
}

func (f fakeAuthenticator) Refresh(
	ctx context.Context,
	rawToken string,
) (featureauth.TokenPair, error) {
	return f.refreshFunc(ctx, rawToken)
}

func (f fakeAuthenticator) Revoke(
	ctx context.Context,
	rawToken string,
) error {
	return f.revokeFunc(ctx, rawToken)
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

			var authService authenticator
			if tt.tokenFn != nil {
				authService = fakeAuthenticator{
					issueFunc: func(
						ctx context.Context,
						userID string,
					) (featureauth.TokenPair, error) {
						accessToken, err := tt.tokenFn(userID)
						if err != nil {
							return featureauth.TokenPair{}, err
						}

						return featureauth.TokenPair{
							AccessToken:  accessToken,
							RefreshToken: "test-refresh-token",
							TokenType:    "Bearer",
						}, nil
					},
				}
			}

			server := newServer(
				":8080",
				fakeDatabase{},
				fakeRedis{},
				userService,
				tokenGenerator,
				authService,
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

func TestAuthenticate(t *testing.T) {
	tests := []struct {
		name           string
		authHeader     string
		tokenManager   tokenManager
		wantStatus     int
		wantUserID     string
		wantNextCalled bool
	}{
		{
			name:       "missing authorization header",
			authHeader: "",
			tokenManager: fakeTokenManager{
				validateFunc: func(string) (string, error) {
					t.Fatal("Validate must not be called")
					return "", nil
				},
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "malformed authorization header",
			authHeader: "Basic some-token",
			tokenManager: fakeTokenManager{
				validateFunc: func(string) (string, error) {
					t.Fatal("Validate must not be called")
					return "", nil
				},
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid token",
			authHeader: "Bearer invalid-token",
			tokenManager: fakeTokenManager{
				validateFunc: func(token string) (string, error) {
					if token != "invalid-token" {
						t.Errorf("unexpected token: %q", token)
					}
					return "", errors.New("invalid token")
				},
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "valid token",
			authHeader: "Bearer valid-token",
			tokenManager: fakeTokenManager{
				validateFunc: func(token string) (string, error) {
					if token != "valid-token" {
						t.Errorf("unexpected token: %q", token)
					}
					return "user-123", nil
				},
			},
			wantStatus:     http.StatusOK,
			wantUserID:     "user-123",
			wantNextCalled: true,
		},
		{
			name:         "token manager unavailable",
			authHeader:   "Bearer valid-token",
			tokenManager: nil,
			wantStatus:   http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newServer(
				":8080",
				fakeDatabase{},
				fakeRedis{},
				nil,
				tt.tokenManager,
			)

			nextCalled := false

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true

				userID, ok := r.Context().Value(userIDContextKey).(string)
				if !ok {
					t.Fatal("user ID not found in request context")
				}

				if userID != tt.wantUserID {
					t.Errorf("user ID = %q, want %q", userID, tt.wantUserID)
				}

				w.WriteHeader(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			rec := httptest.NewRecorder()

			server.authenticate(next).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf(
					"status = %d, want %d; body = %s",
					rec.Code,
					tt.wantStatus,
					rec.Body.String(),
				)
			}

			if nextCalled != tt.wantNextCalled {
				t.Errorf(
					"next called = %v, want %v",
					nextCalled,
					tt.wantNextCalled,
				)
			}
		})
	}
}

func TestCurrentUserEndpoint(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		authHeader   string
		tokenManager tokenManager
		getByIDFunc  func(context.Context, string) (users.User, error)
		wantStatus   int
		wantUserID   string
	}{
		{
			name:       "missing authorization header",
			authHeader: "",
			tokenManager: fakeTokenManager{
				validateFunc: func(string) (string, error) {
					t.Fatal("Validate must not be called")
					return "", nil
				},
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:         "token manager unavailable",
			authHeader:   "Bearer valid-token",
			tokenManager: nil,
			wantStatus:   http.StatusServiceUnavailable,
		},
		{
			name:       "invalid token",
			authHeader: "Bearer invalid-token",
			tokenManager: fakeTokenManager{
				validateFunc: func(string) (string, error) {
					return "", errors.New("invalid token")
				},
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "successful request",
			authHeader: "Bearer valid-token",
			tokenManager: fakeTokenManager{
				validateFunc: func(string) (string, error) {
					return "user-123", nil
				},
			},
			getByIDFunc: func(_ context.Context, id string) (users.User, error) {
				if id != "user-123" {
					t.Errorf("unexpected user ID: %q", id)
				}

				return users.User{
					ID:           id,
					Email:        "alice@example.com",
					DisplayName:  "Alice",
					PasswordHash: "must-not-be-exposed",
					CreatedAt:    now,
					UpdatedAt:    now,
				}, nil
			},
			wantStatus: http.StatusOK,
			wantUserID: "user-123",
		},
		{
			name:       "user not found",
			authHeader: "Bearer valid-token",
			tokenManager: fakeTokenManager{
				validateFunc: func(string) (string, error) {
					return "user-123", nil
				},
			},
			getByIDFunc: func(context.Context, string) (users.User, error) {
				return users.User{}, users.ErrNotFound
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "internal service error",
			authHeader: "Bearer valid-token",
			tokenManager: fakeTokenManager{
				validateFunc: func(string) (string, error) {
					return "user-123", nil
				},
			},
			getByIDFunc: func(context.Context, string) (users.User, error) {
				return users.User{}, errors.New("database connection lost")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var userService userAuthenticator

			if tt.getByIDFunc != nil {
				userService = fakeUserAuthenticator{
					getByIDFunc: tt.getByIDFunc,
				}
			}

			server := newServer(
				":8080",
				fakeDatabase{},
				fakeRedis{},
				userService,
				tt.tokenManager,
			)

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/users/me",
				nil,
			)

			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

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

			if tt.name == "successful request" {
				var response map[string]any

				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				if response["id"] != tt.wantUserID {
					t.Errorf("response ID = %v, want %q", response["id"], tt.wantUserID)
				}

				if _, exists := response["password_hash"]; exists {
					t.Error("response must not contain password_hash")
				}

				if _, exists := response["password"]; exists {
					t.Error("response must not contain password")
				}
			}
		})
	}
}

func TestRefreshEndpoint(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		refreshFn  func(context.Context, string) (featureauth.TokenPair, error)
		wantStatus int
	}{
		{
			name: "successful refresh",
			body: `{"refresh_token":"old-refresh-token"}`,
			refreshFn: func(
				_ context.Context,
				token string,
			) (featureauth.TokenPair, error) {
				if token != "old-refresh-token" {
					t.Errorf("unexpected refresh token: %q", token)
				}

				return featureauth.TokenPair{
					AccessToken:  "new-access-token",
					RefreshToken: "new-refresh-token",
					TokenType:    "Bearer",
				}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "invalid refresh token",
			body: `{"refresh_token":"invalid-token"}`,
			refreshFn: func(
				context.Context,
				string,
			) (featureauth.TokenPair, error) {
				return featureauth.TokenPair{}, featureauth.ErrInvalidRefreshToken
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "refresh token reuse",
			body: `{"refresh_token":"reused-token"}`,
			refreshFn: func(
				context.Context,
				string,
			) (featureauth.TokenPair, error) {
				return featureauth.TokenPair{}, featureauth.ErrRefreshTokenReuse
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "internal error",
			body: `{"refresh_token":"valid-token"}`,
			refreshFn: func(
				context.Context,
				string,
			) (featureauth.TokenPair, error) {
				return featureauth.TokenPair{}, errors.New("database connection lost")
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "invalid JSON",
			body:       `{"refresh_token":`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "unknown JSON field",
			body:       `{"refresh_token":"token","admin":true}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var authService authenticator

			if tt.refreshFn != nil {
				authService = fakeAuthenticator{
					refreshFunc: tt.refreshFn,
				}
			}

			server := newServer(
				":8080",
				fakeDatabase{},
				fakeRedis{},
				nil,
				nil,
				authService,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/auth/refresh",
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

			if tt.name == "successful refresh" {
				var response featureauth.TokenPair

				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				if response.AccessToken != "new-access-token" {
					t.Errorf("unexpected access token: %q", response.AccessToken)
				}

				if response.RefreshToken != "new-refresh-token" {
					t.Errorf("unexpected refresh token: %q", response.RefreshToken)
				}

				if response.TokenType != "Bearer" {
					t.Errorf("token type = %q, want Bearer", response.TokenType)
				}
			}
		})
	}
}

func TestLogoutEndpoint(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		revokeFn   func(context.Context, string) error
		wantStatus int
	}{
		{
			name: "successful logout",
			body: `{"refresh_token":"valid-refresh-token"}`,
			revokeFn: func(
				_ context.Context,
				token string,
			) error {
				if token != "valid-refresh-token" {
					t.Errorf("unexpected refresh token: %q", token)
				}

				return nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "invalid refresh token",
			body: `{"refresh_token":"invalid-token"}`,
			revokeFn: func(context.Context, string) error {
				return featureauth.ErrInvalidRefreshToken
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "internal error",
			body: `{"refresh_token":"valid-token"}`,
			revokeFn: func(context.Context, string) error {
				return errors.New("database connection lost")
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "invalid JSON",
			body:       `{"refresh_token":`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "unknown JSON field",
			body:       `{"refresh_token":"token","admin":true}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var authService authenticator

			if tt.revokeFn != nil {
				authService = fakeAuthenticator{
					revokeFunc: tt.revokeFn,
				}
			}

			server := newServer(
				":8080",
				fakeDatabase{},
				fakeRedis{},
				nil,
				nil,
				authService,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/auth/logout",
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

			if tt.name == "successful logout" {
				var response map[string]string

				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				if response["status"] != "logged out" {
					t.Errorf("status = %q, want %q", response["status"], "logged out")
				}
			}
		})
	}
}
