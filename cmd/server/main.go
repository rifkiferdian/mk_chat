package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/database"
	"company-chat/internal/modules/chat"
	"company-chat/internal/platform/paths"
	"company-chat/internal/router"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server_stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	root, err := paths.ProjectRoot()
	if err != nil {
		return err
	}
	if err = database.Migrate(db, filepath.Join(root, "migrations")); err != nil {
		return err
	}
	cipher, err := chat.NewMessageCipher(cfg.ChatEncryptionKey)
	if err != nil {
		return err
	}
	migrated, err := cipher.Migrate(ctx, db)
	if err != nil {
		return err
	}
	if migrated > 0 {
		slog.Info("chat_messages_encrypted", "count", migrated)
	}
	bootstrapCtx, cancel := context.WithTimeout(ctx, cfg.Database.QueryTimeout)
	err = database.BootstrapSuperAdmin(bootstrapCtx, db, cfg.Bootstrap)
	cancel()
	if err != nil && !errors.Is(err, database.ErrBootstrapUserExists) {
		return err
	}
	if errors.Is(err, database.ErrBootstrapUserExists) {
		slog.Warn("bootstrap_skipped", "reason", err)
	} else if cfg.Bootstrap.Email != "" {
		slog.Info("bootstrap_complete", "email", cfg.Bootstrap.Email)
	}
	engine, err := router.NewWithContext(ctx, cfg, db)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: cfg.App.Address, Handler: engine, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("server_started", "address", cfg.App.Address, "environment", cfg.App.Environment)
		errCh <- server.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	case err = <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
