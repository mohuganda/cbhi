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

	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/database"
	"github.com/moh-uganda/cbhi/backend/internal/migration"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"github.com/moh-uganda/cbhi/backend/internal/server"
	"github.com/moh-uganda/cbhi/backend/internal/service"
	"github.com/moh-uganda/cbhi/backend/migrations"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		os.Exit(runMigrate(ctx, os.Args[2:]))
	}

	cfg, err := config.Load()
	if err != nil {
		slog.Error("load configuration", "error", err)
		os.Exit(1)
	}

	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	tokens := service.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTL)
	if cfg.DormantAccountDays > 0 {
		go deactivateDormantAccounts(ctx, repository.NewUserRepository(db), cfg.DormantAccountDays)
	}
	api := server.New(cfg.HTTPAddr, db, tokens, cfg.Nationalities, cfg.RateLimits, cfg.DormantAccountDays)
	go func() {
		slog.Info("API listening", "address", api.Addr)
		if err := api.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("serve API", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := api.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown API", "error", err)
	}
}

// runMigrate handles `api migrate ...`. It needs only DATABASE_URL, so schema
// changes can be applied before the rest of the configuration is in place.
func runMigrate(ctx context.Context, args []string) int {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		return 1
	}
	if err := migration.Run(ctx, migrations.Files, databaseURL, args, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// deactivateDormantAccounts runs daily; the last active administrator is always kept.
func deactivateDormantAccounts(ctx context.Context, users *repository.UserRepository, days int) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		result, err := users.DeactivateDormant(ctx, days)
		if err != nil {
			if ctx.Err() == nil {
				slog.Error("deactivate dormant accounts", "error", err)
			}
		} else if len(result.Deactivated) > 0 || len(result.Kept) > 0 {
			slog.Info("deactivated dormant accounts", "days", days, "deactivated", result.Deactivated, "kept_last_administrator", result.Kept)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
