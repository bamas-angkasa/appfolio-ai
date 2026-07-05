package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
	httpapi "github.com/example/appfolio-ai-assistant/backend/internal/http"
	"github.com/example/appfolio-ai-assistant/backend/internal/reports"
	"github.com/example/appfolio-ai-assistant/backend/internal/repository"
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
	registry := reports.DefaultRegistry(cfg)
	if err = repo.UpsertReportSources(ctx, cfg.OrganizationID, registry); err != nil {
		slog.Error("report registry persistence failed", "error", err)
		os.Exit(1)
	}
	server := httpapi.New(cfg, repo, registry)
	go func() {
		if err := server.Start(cfg.HTTPAddr); err != nil {
			slog.Info("server stopped", "error", err)
		}
	}()
	<-ctx.Done()
	_ = server.Shutdown(context.Background())
}
