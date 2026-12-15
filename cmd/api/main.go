package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bidmybl/collab-space/internal/config"
	featureauth "github.com/bidmybl/collab-space/internal/features/auth"
	"github.com/bidmybl/collab-space/internal/features/documents"
	"github.com/bidmybl/collab-space/internal/features/users"
	"github.com/bidmybl/collab-space/internal/features/workspaces"
	jwtauth "github.com/bidmybl/collab-space/internal/platform/auth"
	platformcsrf "github.com/bidmybl/collab-space/internal/platform/csrf"
	"github.com/bidmybl/collab-space/internal/platform/database"
	"github.com/bidmybl/collab-space/internal/platform/realtime"
	redisclient "github.com/bidmybl/collab-space/internal/platform/redis"
	httpserver "github.com/bidmybl/collab-space/internal/transport/http"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(); err != nil {
		slog.Error("application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	startupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	pool, err := database.NewPostgresPool(startupCtx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("initialize postgres: %w", err)
	}
	defer pool.Close()

	slog.Info("postgres connected")

	redisClient, err := redisclient.NewClient(
		startupCtx,
		cfg.RedisAddr,
		cfg.RedisPassword,
		cfg.RedisDB,
	)
	if err != nil {
		return fmt.Errorf("initialize redis: %w", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			slog.Error("failed to close Redis client", "error", err)
		}
	}()

	slog.Info("redis connected")

	userRepository := users.NewPostgresRepository(pool)
	userService := users.NewService(userRepository)

	workspaceRepository := workspaces.NewPostgresRepository(pool)
	workspaceService := workspaces.NewService(workspaceRepository)
	documentRepository := documents.NewPostgresRepository(pool)
	documentService := documents.NewService(documentRepository)
	realtimeHub := realtime.NewHub(redisClient)

	privateKeyPEM, err := os.ReadFile(cfg.JWTPrivateKeyPath)
	if err != nil {
		return fmt.Errorf("read JWT private key: %w", err)
	}

	publicKeyPEM, err := os.ReadFile(cfg.JWTPublicKeyPath)
	if err != nil {
		return fmt.Errorf("read JWT public key: %w", err)
	}

	jwtManager, err := jwtauth.NewJWTManager(
		privateKeyPEM,
		publicKeyPEM,
		cfg.JWTTTL,
	)
	if err != nil {
		return fmt.Errorf("initialize JWT manager: %w", err)
	}

	slog.Info("JWT manager initialized")

	refreshTokenRepository := featureauth.NewPostgresRepository(pool)

	refreshTokenService, err := featureauth.NewService(
		refreshTokenRepository,
		jwtManager,
		30*24*time.Hour,
	)
	if err != nil {
		return fmt.Errorf("initialize refresh token service: %w", err)
	}
	csrfManager, err := platformcsrf.NewManager(cfg.CSRFSecret)
	if err != nil {
		return fmt.Errorf("initialize CSRF manager: %w", err)
	}

	server := httpserver.NewWithCookieSessions(
		cfg.HTTPAddr,
		pool,
		redisClient,
		userService,
		jwtManager,
		refreshTokenService,
		workspaceService,
		documentService,
		realtimeHub,
		csrfManager,
		httpserver.CookieSessionOptions{
			Secure:          cfg.CookieSecure,
			AccessTokenTTL:  cfg.JWTTTL,
			RefreshTokenTTL: 30 * 24 * time.Hour,
		},
	)

	serverErr := make(chan error, 1)

	go func() {
		serverErr <- server.Start()
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}

	case <-ctx.Done():
		slog.Info("shutdown signal received")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown HTTP server: %w", err)
	}

	if err := <-serverErr; err != nil {
		return fmt.Errorf("http server stopped unexpectedly: %w", err)
	}

	slog.Info("application stopped")

	return nil
}
