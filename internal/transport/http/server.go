package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"time"

	"github.com/bidmybl/collab-space/internal/features/auth"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type databasePinger interface {
	Ping(context.Context) error
}

type redisPinger interface {
	Ping(context.Context) error
}

type tokenManager interface {
	Generate(userID string) (string, error)
	Validate(tokenString string) (string, error)
}

type authenticator interface {
	Issue(ctx context.Context, userID string) (auth.TokenPair, error)
	Refresh(ctx context.Context, rawToken string) (auth.TokenPair, error)
	Revoke(ctx context.Context, rawToken string) error
}

type redisHealthChecker struct {
	client *redis.Client
}

func (r redisHealthChecker) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

type Server struct {
	server       *nethttp.Server
	db           databasePinger
	redis        redisPinger
	userService  userAuthenticator
	tokenManager tokenManager
	authService  authenticator
}

func New(
	addr string,
	db *pgxpool.Pool,
	redisClient *redis.Client,
	userService userAuthenticator,
	tokenManager tokenManager,
	authServices ...authenticator,
) *Server {
	return newServer(
		addr,
		db,
		redisHealthChecker{client: redisClient},
		userService,
		tokenManager,
		authServices...,
	)
}

func newServer(
	addr string,
	db databasePinger,
	redisClient redisPinger,
	userService userAuthenticator,
	tokenManager tokenManager,
	authServices ...authenticator,
) *Server {
	s := &Server{
		db:           db,
		redis:        redisClient,
		userService:  userService,
		tokenManager: tokenManager,
	}

	if len(authServices) > 0 {
		s.authService = authServices[0]
	}

	mux := nethttp.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /ready", s.ready)
	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/refresh", s.refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.Handle(
		"GET /api/v1/users/me",
		s.authenticate(nethttp.HandlerFunc(s.currentUser)),
	)

	s.server = &nethttp.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return s
}

func (s *Server) Start() error {
	slog.Info("starting HTTP server", "addr", s.server.Addr)

	err := s.server.ListenAndServe()
	if errors.Is(err, nethttp.ErrServerClosed) {
		return nil
	}

	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

func (s *Server) health(w nethttp.ResponseWriter, r *nethttp.Request) {
	writeJSON(w, nethttp.StatusOK, map[string]string{
		"status": "ok",
	})
}

func (s *Server) ready(w nethttp.ResponseWriter, r *nethttp.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.db.Ping(ctx); err != nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
		})
		return
	}

	if err := s.redis.Ping(ctx); err != nil {
		writeJSON(w, nethttp.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
		})
		return
	}

	writeJSON(w, nethttp.StatusOK, map[string]string{
		"status": "ready",
	})
}

func writeJSON(w nethttp.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("failed to write HTTP response", "error", err)
	}
}
