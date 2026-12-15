package config

import (
	"testing"
	"time"
)

const (
	testPrivateKeyPath = "secrets/jwt_private.pem"
	testPublicKeyPath  = "secrets/jwt_public.pem"
	testCSRFSecret     = "01234567890123456789012345678901"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{
			name: "default config",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
				"CSRF_SECRET":          testCSRFSecret,
			},
			want: Config{
				DatabaseURL:       "postgres://localhost/collabspace",
				RedisAddr:         "localhost:6379",
				RedisDB:           0,
				HTTPAddr:          ":8080",
				JWTPrivateKeyPath: testPrivateKeyPath,
				JWTPublicKeyPath:  testPublicKeyPath,
				JWTTTL:            15 * time.Minute,
				CSRFSecret:        testCSRFSecret,
				CookieSecure:      true,
			},
		},
		{
			name: "custom config",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"REDIS_ADDR":           "redis:6379",
				"REDIS_PASSWORD":       "redis-secret",
				"REDIS_DB":             "2",
				"HTTP_ADDR":            "127.0.0.1:9000",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
				"JWT_TTL":              "30m",
				"CSRF_SECRET":          testCSRFSecret,
				"COOKIE_SECURE":        "false",
			},
			want: Config{
				DatabaseURL:       "postgres://localhost/collabspace",
				RedisAddr:         "redis:6379",
				RedisPassword:     "redis-secret",
				RedisDB:           2,
				HTTPAddr:          "127.0.0.1:9000",
				JWTPrivateKeyPath: testPrivateKeyPath,
				JWTPublicKeyPath:  testPublicKeyPath,
				JWTTTL:            30 * time.Minute,
				CSRFSecret:        testCSRFSecret,
				CookieSecure:      false,
			},
		},
		{
			name: "missing database url",
			env: map[string]string{
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
			},
			wantErr: true,
		},
		{
			name: "missing private key path",
			env: map[string]string{
				"DATABASE_URL":        "postgres://localhost/collabspace",
				"JWT_PUBLIC_KEY_PATH": testPublicKeyPath,
			},
			wantErr: true,
		},
		{
			name: "missing public key path",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
			},
			wantErr: true,
		},
		{
			name: "invalid jwt ttl",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
				"JWT_TTL":              "invalid",
			},
			wantErr: true,
		},
		{
			name: "non-positive jwt ttl",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
				"JWT_TTL":              "0s",
			},
			wantErr: true,
		},
		{
			name: "invalid redis db",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
				"REDIS_DB":             "invalid",
			},
			wantErr: true,
		},
		{
			name: "negative redis db",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
				"REDIS_DB":             "-1",
			},
			wantErr: true,
		},
		{
			name: "missing csrf secret",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
				"CSRF_SECRET":          "",
			},
			wantErr: true,
		},
		{
			name: "invalid cookie secure",
			env: map[string]string{
				"DATABASE_URL":         "postgres://localhost/collabspace",
				"JWT_PRIVATE_KEY_PATH": testPrivateKeyPath,
				"JWT_PUBLIC_KEY_PATH":  testPublicKeyPath,
				"CSRF_SECRET":          testCSRFSecret,
				"COOKIE_SECURE":        "sometimes",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "")
			t.Setenv("REDIS_ADDR", "")
			t.Setenv("REDIS_PASSWORD", "")
			t.Setenv("REDIS_DB", "")
			t.Setenv("HTTP_ADDR", "")
			t.Setenv("JWT_PRIVATE_KEY_PATH", "")
			t.Setenv("JWT_PUBLIC_KEY_PATH", "")
			t.Setenv("JWT_TTL", "")
			t.Setenv("CSRF_SECRET", testCSRFSecret)
			t.Setenv("COOKIE_SECURE", "")

			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			got, err := Load()

			if (err != nil) != tt.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if got != tt.want {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
