package sync

import (
	"context"
	"errors"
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
	RecordRunError(context.Context, string, string, bool, string, string) error
	RowsForReplay(context.Context, string, string) ([]repository.ReplayRow, error)
}

func (s *Service) Replay(ctx context.Context, org, runID string) (map[string]int, error) {
	rows, err := s.repo.RowsForReplay(ctx, org, runID)
	if err != nil {
		return nil, err
	}
	mapped, failed := 0, 0
	for _, row := range rows {
		if mapErr := s.repo.MapRow(ctx, org, row.Source, row.ID, row.Raw); mapErr != nil {
			failed++
		} else {
			mapped++
		}
	}
	return map[string]int{"selected": len(rows), "mapped": mapped, "failed": failed}, nil
}

type Service struct {
	repo     Store
	registry reports.Registry
	client   reports.Runner
}

func New(repo Store, registry reports.Registry, client reports.Runner) *Service {
	return &Service{repo: repo, registry: registry, client: client}
}

func (s *Service) Queue(ctx context.Context, org, key string, filters map[string]any) (string, error) {
	if _, _, err := s.registry.Resolve(key, filters); err != nil {
		return "", err
	}
	return s.repo.CreateRun(ctx, org, key, filters)
}

func (s *Service) Execute(ctx context.Context, org, id, key string, filters map[string]any) error {
	if s.client == nil {
		return fmt.Errorf("AppFolio runner is not configured")
	}
	d, payload, err := s.registry.Resolve(key, filters)
	if err != nil {
		retryable, code := false, "report_execution_failed"
		var httpError *reports.HTTPError
		if errors.As(err, &httpError) {
			retryable = httpError.Retryable
			code = fmt.Sprintf("appfolio_http_%d", httpError.StatusCode)
		}
		_ = s.repo.RecordRunError(ctx, id, "report_execution", retryable, code, err.Error())
		_ = s.repo.SetRunStatus(ctx, id, "failed", err.Error())
		return err
	}
	if err = s.repo.SetRunStatus(ctx, id, "running", ""); err != nil {
		return err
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
		retryable, code := false, "report_execution_failed"
		var httpError *reports.HTTPError
		if errors.As(err, &httpError) {
			retryable = httpError.Retryable
			code = fmt.Sprintf("appfolio_http_%d", httpError.StatusCode)
		}
		_ = s.repo.RecordRunError(ctx, id, "report_execution", retryable, code, err.Error())
		_ = s.repo.SetRunStatus(ctx, id, "failed", err.Error())
		return err
	}
	status, summary := "succeeded", ""
	if failed > 0 {
		status, summary = "partially_failed", fmt.Sprintf("%d row(s) failed mapping", failed)
	}
	return s.repo.SetRunStatus(ctx, id, status, summary)
}
func (s *Service) Run(ctx context.Context, org, key string, filters map[string]any) (string, error) {
	id, err := s.Queue(ctx, org, key, filters)
	if err != nil {
		return "", err
	}
	return id, s.Execute(ctx, org, id, key, filters)
}
