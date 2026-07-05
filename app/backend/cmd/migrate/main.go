package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
	"github.com/example/appfolio-ai-assistant/backend/internal/database"
)

func main() {
	if err := config.LoadDotEnv(".env"); err != nil {
		slog.Error("local environment file invalid", "error", err)
		os.Exit(1)
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	directory := os.Getenv("MIGRATIONS_DIR")
	if directory == "" {
		directory = "./migrations"
	}
	if err := database.Migrate(context.Background(), databaseURL, directory); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations complete")
}
