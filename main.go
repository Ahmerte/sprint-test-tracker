// Command sprint-test-tracker serves an unofficial student showcase site
// for the Okan University Computer Engineering Department.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const shutdownTimeout = 20 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg := LoadConfig(os.Getenv)
	app, err := NewApp(cfg)
	if err != nil {
		logger.Error("startup failed", "err", err)
		os.Exit(1)
	}

	// The database is optional so the app still starts before PostgreSQL is
	// linked on VibeHub. When DATABASE_URL is set, a connection or migration
	// failure stops the app: better to fail loudly than to run half-working.
	if cfg.DatabaseURL != "" {
		store, err := OpenStore(context.Background(), cfg.DatabaseURL)
		if err != nil {
			logger.Error("database connect failed", "err", err)
			os.Exit(1)
		}
		defer store.Close()
		if err := store.Migrate(context.Background()); err != nil {
			logger.Error("database migration failed", "err", err)
			os.Exit(1)
		}
		app.store = store
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	go func() {
		logger.Info("listening", "port", cfg.Port,
			"llm", cfg.LLM.Enabled(), "mail", cfg.Mail.Enabled(), "auth", cfg.Auth.Enabled(), "db", app.store != nil)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down", "timeout", shutdownTimeout.String())
	app.SetNotReady()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "err", err)
		os.Exit(1)
	}
	logger.Info("stopped")
}
