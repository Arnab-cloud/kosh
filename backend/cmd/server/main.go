// Command server runs the kosh JSON API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Arnab-cloud/kosh/backend/internal/api"
	"github.com/Arnab-cloud/kosh/backend/internal/config"
	"github.com/Arnab-cloud/kosh/backend/internal/migrate"
	"github.com/Arnab-cloud/kosh/backend/internal/store"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.AutoMigrate {
		migrateCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		err := migrate.Up(migrateCtx, cfg.DatabaseURL, logger)
		cancel()
		if err != nil {
			return err
		}
	}

	// pgxpool.New does not dial eagerly, so startup stays fast on a free host;
	// /healthz and the first request surface connection problems.
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create connection pool: %w", err)
	}
	defer pool.Close()

	if cfg.CORSAllowedOrigin == "" {
		logger.Warn("CORS_ALLOWED_ORIGIN is not set; browsers will not be able to call this API")
	}

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: api.New(api.Options{
			Store:         store.New(pool),
			Token:         cfg.APIToken,
			AllowedOrigin: cfg.CORSAllowedOrigin,
			Logger:        logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", srv.Addr)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("listen: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return nil
}
