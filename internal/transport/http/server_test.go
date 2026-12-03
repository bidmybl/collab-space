package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeDatabase struct {
	err error
}

func (f fakeDatabase) Ping(context.Context) error {
	return f.err
}

type fakeRedis struct {
	err error
}

func (f fakeRedis) Ping(context.Context) error {
	return f.err
}

func TestHealth(t *testing.T) {
	server := newServer(
		":8080",
		fakeDatabase{},
		fakeRedis{},
		nil,
		nil,
	)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	server.server.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	if contentType := rec.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}

	if rec.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Errorf("body = %q, want health response", rec.Body.String())
	}
}

func TestReady(t *testing.T) {
	tests := []struct {
		name        string
		databaseErr error
		redisErr    error
		wantStatus  int
	}{
		{
			name:       "all dependencies available",
			wantStatus: http.StatusOK,
		},
		{
			name:        "database unavailable",
			databaseErr: errors.New("database unavailable"),
			wantStatus:  http.StatusServiceUnavailable,
		},
		{
			name:       "redis unavailable",
			redisErr:   errors.New("redis unavailable"),
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:        "all dependencies unavailable",
			databaseErr: errors.New("database unavailable"),
			redisErr:    errors.New("redis unavailable"),
			wantStatus:  http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newServer(
				":8080",
				fakeDatabase{err: tt.databaseErr},
				fakeRedis{err: tt.redisErr},
				nil,
				nil,
			)

			req := httptest.NewRequest(http.MethodGet, "/ready", nil)
			rec := httptest.NewRecorder()

			server.server.Handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}
