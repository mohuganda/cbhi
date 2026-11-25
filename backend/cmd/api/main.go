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

	"github.com/moh-uganda/cbhi/backend/internal/config"
	"github.com/moh-uganda/cbhi/backend/internal/database"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"github.com/moh-uganda/cbhi/backend/internal/server"
	"github.com/moh-uganda/cbhi/backend/internal/service"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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

	go removeExpiredIdempotencyKeys(ctx, repository.NewIdempotencyRepository(db))

	tokens := service.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTL)
	api := server.New(cfg.HTTPAddr, db, tokens)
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

// removeExpiredIdempotencyKeys deletes idempotency records past their retention
// period. Expired records are already ignored, so this only reclaims space.
func removeExpiredIdempotencyKeys(ctx context.Context, keys *repository.IdempotencyRepository) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if removed, err := keys.DeleteExpired(ctx, time.Now()); err != nil {
			if ctx.Err() == nil {
				slog.Error("remove expired idempotency keys", "error", err)
			}
		} else if removed > 0 {
			slog.Info("removed expired idempotency keys", "count", removed)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
