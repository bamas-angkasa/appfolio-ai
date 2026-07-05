package sync

import (
	"context"
	"errors"
	"testing"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
	"github.com/example/appfolio-ai-assistant/backend/internal/reports"
	"github.com/example/appfolio-ai-assistant/backend/internal/repository"
)

type memoryStore struct {
	events         []string
	statuses       []string
	failRow        int
	row            int
	mapped, failed int
	replayRows     []repository.ReplayRow
}

type failingRunner struct{ err error }

func (f failingRunner) Run(context.Context, string, reports.Definition, map[string]any, func(int, reports.Page) error) error {
	return f.err
}

func (m *memoryStore) RowsForReplay(context.Context, string, string) ([]repository.ReplayRow, error) {
	return m.replayRows, nil
}

func (m *memoryStore) CreateRun(context.Context, string, string, map[string]any) (string, error) {
	m.events = append(m.events, "create")
	return "run-1", nil
}
func (m *memoryStore) SetRunStatus(_ context.Context, _, status, _ string) error {
	m.events = append(m.events, "status:"+status)
	m.statuses = append(m.statuses, status)
	return nil
}
func (m *memoryStore) StorePage(_ context.Context, _, _ string, _ int, rows []map[string]any) ([]repository.RawRow, error) {
	m.events = append(m.events, "raw")
	out := make([]repository.RawRow, len(rows))
	for i, row := range rows {
		out[i] = repository.RawRow{ID: "row", Raw: row}
	}
	return out, nil
}
func (m *memoryStore) MapRow(context.Context, string, string, string, map[string]any) error {
	m.events = append(m.events, "map")
	m.row++
	if m.row == m.failRow {
		return errors.New("bad row")
	}
	return nil
}
func (m *memoryStore) UpdateRunCounts(_ context.Context, _ string, mapped, failed int) error {
	m.mapped, m.failed = mapped, failed
	return nil
}
func (m *memoryStore) RecordRunError(context.Context, string, string, bool, string, string) error {
	m.events = append(m.events, "run-error")
	return nil
}

func TestFixtureSyncPersistsRawBeforeMapping(t *testing.T) {
	store := &memoryStore{}
	service := New(store, reports.DefaultRegistry(config.Config{}), reports.FixtureRunner{})
	id, err := service.Run(context.Background(), "org", "property_directory", map[string]any{})
	if err != nil || id != "run-1" {
		t.Fatalf("id=%s err=%v", id, err)
	}
	want := []string{"create", "status:running", "raw", "map", "status:succeeded"}
	if len(store.events) != len(want) {
		t.Fatalf("events=%v", store.events)
	}
	for i := range want {
		if store.events[i] != want[i] {
			t.Fatalf("events=%v", store.events)
		}
	}
}

func TestRowFailureProducesPartialStatus(t *testing.T) {
	store := &memoryStore{failRow: 1}
	service := New(store, reports.DefaultRegistry(config.Config{}), reports.FixtureRunner{})
	_, err := service.Run(context.Background(), "org", "property_directory", nil)
	if err != nil {
		t.Fatal(err)
	}
	if store.statuses[len(store.statuses)-1] != "partially_failed" || store.failed != 1 {
		t.Fatalf("statuses=%v failed=%d", store.statuses, store.failed)
	}
}

func TestReportFailureProducesFailedStatusAndStructuredError(t *testing.T) {
	store := &memoryStore{}
	service := New(store, reports.DefaultRegistry(config.Config{}), failingRunner{err: &reports.HTTPError{StatusCode: 429, Retryable: true}})
	_, err := service.Run(context.Background(), "org", "property_directory", nil)
	if err == nil {
		t.Fatal("report failure was ignored")
	}
	if store.statuses[len(store.statuses)-1] != "failed" || store.events[len(store.events)-2] != "run-error" {
		t.Fatalf("statuses=%v events=%v", store.statuses, store.events)
	}
}

func TestAllSixMVPFixturesCanRun(t *testing.T) {
	for _, key := range []string{"property_directory", "unit_directory", "tenant_directory", "owner_directory", "vendor_directory", "work_order"} {
		t.Run(key, func(t *testing.T) {
			store := &memoryStore{}
			service := New(store, reports.DefaultRegistry(config.Config{}), reports.FixtureRunner{})
			if _, err := service.Run(context.Background(), "org", key, nil); err != nil {
				t.Fatal(err)
			}
			if store.mapped != 1 {
				t.Fatalf("mapped=%d", store.mapped)
			}
		})
	}
}

func TestReplayUsesStoredRawRows(t *testing.T) {
	store := &memoryStore{replayRows: []repository.ReplayRow{{ID: "row-1", Source: "property_directory", Raw: map[string]any{"property_id": "P1"}}}}
	service := New(store, reports.DefaultRegistry(config.Config{}), reports.FixtureRunner{})
	result, err := service.Replay(context.Background(), "org", "run")
	if err != nil || result["mapped"] != 1 || store.events[0] != "map" {
		t.Fatalf("result=%v events=%v err=%v", result, store.events, err)
	}
}
