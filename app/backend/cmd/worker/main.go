package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
	"github.com/example/appfolio-ai-assistant/backend/internal/reports"
	"github.com/example/appfolio-ai-assistant/backend/internal/repository"
	syncservice "github.com/example/appfolio-ai-assistant/backend/internal/sync"
)

func main() {
	if err := config.LoadDotEnv(".env"); err != nil {
		slog.Error("local environment file invalid", "error", err)
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("configuration invalid", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	repo, err := repository.NewPostgres(ctx, cfg.DatabaseURL, cfg.OrganizationID)
	if err != nil {
		slog.Error("database unavailable", "error", err)
		os.Exit(1)
	}
	defer repo.Close()
	runner, err := reports.NewConfiguredRunner(cfg)
	if err != nil {
		slog.Error("report runner unavailable", "error", err)
		os.Exit(1)
	}
	registry := reports.DefaultRegistry(cfg)
	if err = repo.UpsertReportSources(ctx, cfg.OrganizationID, registry); err != nil {
		slog.Error("report registry persistence failed", "error", err)
		os.Exit(1)
	}
	service := syncservice.New(repo, registry, runner)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	slog.Info("sync worker ready")
	for {
		run, ok, claimErr := repo.ClaimPendingRun(ctx)
		if claimErr != nil {
			slog.Error("claim failed", "error", claimErr)
		} else if ok {
			if executeErr := service.Execute(ctx, run.OrganizationID, run.ID, run.SourceKey, run.Filters); executeErr != nil {
				slog.Error("sync failed", "run_id", run.ID, "error", executeErr)
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
