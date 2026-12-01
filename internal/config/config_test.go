package config

import (
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{
			name: "missing database url",
			env: map[string]string{
				"REDIS_ADDR": "localhost:6379",
			},
			wantErr: true,
		},
		{
			name: "default redis config",
			env: map[string]string{
				"DATABASE_URL": "postgres://localhost/collabspace",
			},
			want: Config{
				DatabaseURL: "postgres://localhost/collabspace",
				RedisAddr:   "localhost:6379",
				RedisDB:     0,
				HTTPAddr:    ":8080",
			},
		},
		{
			name: "custom redis config",
			env: map[string]string{
				"DATABASE_URL":   "postgres://localhost/collabspace",
				"REDIS_ADDR":     "redis:6379",
				"REDIS_PASSWORD": "secret",
				"REDIS_DB":       "2",
				"HTTP_ADDR":      "127.0.0.1:9000",
			},
			want: Config{
				DatabaseURL:   "postgres://localhost/collabspace",
				RedisAddr:     "redis:6379",
				RedisPassword: "secret",
				RedisDB:       2,
				HTTPAddr:      "127.0.0.1:9000",
			},
		},
		{
			name: "invalid redis db",
			env: map[string]string{
				"DATABASE_URL": "postgres://localhost/collabspace",
				"REDIS_DB":     "invalid",
			},
			wantErr: true,
		},
		{
			name: "negative redis db",
			env: map[string]string{
				"DATABASE_URL": "postgres://localhost/collabspace",
				"REDIS_DB":     "-1",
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
