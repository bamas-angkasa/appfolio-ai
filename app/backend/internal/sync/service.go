package sync

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/example/appfolio-ai-assistant/backend/internal/reports"
	"github.com/example/appfolio-ai-assistant/backend/internal/repository"
)

type Store interface {
	CreateRun(context.Context, string, string, map[string]any) (string, error)
	SetRunStatus(context.Context, string, string, string) error
	StorePage(context.Context, string, string, int, []map[string]any) ([]repository.RawRow, error)
	MapRow(context.Context, string, string, string, map[string]any) error
	UpdateRunCounts(context.Context, string, int, int) error
}
type Service struct {
	repo     Store
	registry reports.Registry
	client   reports.Runner
}

func New(repo Store, registry reports.Registry, client reports.Runner) *Service {
	return &Service{repo: repo, registry: registry, client: client}
}
func (s *Service) Run(ctx context.Context, org, key string, filters map[string]any) (string, error) {
	if s.client == nil {
		return "", fmt.Errorf("AppFolio client is not configured")
	}
	d, payload, err := s.registry.Resolve(key, filters)
	if err != nil {
		return "", err
	}
	id, err := s.repo.CreateRun(ctx, org, key, filters)
	if err != nil {
		return "", err
	}
	if err = s.repo.SetRunStatus(ctx, id, "running", ""); err != nil {
		return id, err
	}
	mapped, failed := 0, 0
	err = s.client.Run(ctx, id, d, payload, func(page int, p reports.Page) error {
		raw, storeErr := s.repo.StorePage(ctx, id, key, page, p.Results)
		if storeErr != nil {
			return storeErr
		}
		for _, row := range raw {
			if mapErr := s.repo.MapRow(ctx, org, key, row.ID, row.Raw); mapErr != nil {
				failed++
				slog.Warn("report row mapping failed", "run_id", id, "row_id", row.ID, "error", mapErr)
			} else {
				mapped++
			}
		}
		return s.repo.UpdateRunCounts(ctx, id, mapped, failed)
	})
	if err != nil {
		_ = s.repo.SetRunStatus(ctx, id, "failed", err.Error())
		return id, err
	}
	status := "succeeded"
	summary := ""
	if failed > 0 {
		status = "partially_failed"
		summary = fmt.Sprintf("%d row(s) failed mapping", failed)
	}
	if err = s.repo.SetRunStatus(ctx, id, status, summary); err != nil {
		return id, err
	}
	return id, nil
}
