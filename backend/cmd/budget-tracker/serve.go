package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	dbmigrations "budgettracker/db"
	"budgettracker/internal/config"
	"budgettracker/internal/logging"
	"budgettracker/internal/server"
	"budgettracker/internal/store"
)

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger := logging.New(os.Stdout, cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()
	if err := store.VerifyMigrationHistory(ctx, db, dbmigrations.Migrations, "migrations"); err != nil {
		return fmt.Errorf("verify migration history: %w", err)
	}

	staticDir := cfg.StaticDir
	if staticDir != "" {
		if info, statErr := os.Stat(staticDir); statErr != nil || !info.IsDir() {
			logger.Warn("static directory unavailable; using embedded assets",
				"path", staticDir,
				"error", statErr,
			)
			staticDir = ""
		}
	}

	handler, err := server.New(server.Deps{
		Logger:        logger,
		DB:            db,
		StaticDir:     staticDir,
		SecureCookies: cfg.Env == "production",
	})
	if err != nil {
		return fmt.Errorf("build HTTP handler: %w", err)
	}

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "addr", cfg.HTTPAddr)
		errCh <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shut down HTTP server: %w", err)
		}
		return nil
	}
}
