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
	"github.com/bidmybl/collab-space/internal/features/users"
	"github.com/bidmybl/collab-space/internal/platform/database"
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
	defer redisClient.Close()

	slog.Info("redis connected")

	userRepository := users.NewPostgresRepository(pool)
	userService := users.NewService(userRepository)

	server := httpserver.New(
		cfg.HTTPAddr,
		pool,
		redisClient,
		userService,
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

	// Дожидаемся завершения горутины HTTP-сервера.
	if err := <-serverErr; err != nil {
		return fmt.Errorf("http server stopped unexpectedly: %w", err)
	}

	slog.Info("application stopped")

	return nil

}
