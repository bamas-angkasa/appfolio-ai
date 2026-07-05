package repository_test

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/example/appfolio-ai-assistant/backend/internal/config"
	"github.com/example/appfolio-ai-assistant/backend/internal/reports"
	"github.com/example/appfolio-ai-assistant/backend/internal/repository"
	syncservice "github.com/example/appfolio-ai-assistant/backend/internal/sync"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testOrganization = "00000000-0000-0000-0000-000000000001"

func TestPostgresFixtureSyncAndIsolation(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is required; it must point to a disposable database")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	applyMigration(t, ctx, admin, "000001_reports_and_canonical.down.sql", true)
	applyMigration(t, ctx, admin, "000001_reports_and_canonical.up.sql", false)
	const runtimeUser = "appfolio_test_runtime"
	const runtimePassword = "appfolio_test_runtime_password"
	_, err = admin.Exec(ctx, `DO $$ BEGIN IF NOT EXISTS(SELECT FROM pg_roles WHERE rolname='appfolio_test_runtime') THEN CREATE ROLE appfolio_test_runtime LOGIN PASSWORD 'appfolio_test_runtime_password'; ELSE ALTER ROLE appfolio_test_runtime WITH LOGIN PASSWORD 'appfolio_test_runtime_password'; END IF; END $$`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, `GRANT USAGE ON SCHEMA public TO appfolio_test_runtime`); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, `GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA public TO appfolio_test_runtime`); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, `GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO appfolio_test_runtime`); err != nil {
		t.Fatal(err)
	}
	runtimeURL := withCredentials(t, databaseURL, runtimeUser, runtimePassword)
	repo, err := repository.NewPostgres(ctx, runtimeURL, testOrganization)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	registry := reports.DefaultRegistry(config.Config{})
	if err = repo.UpsertReportSources(ctx, testOrganization, registry); err != nil {
		t.Fatal(err)
	}
	service := syncservice.New(repo, registry, reports.FixtureRunner{})
	keys := []string{"property_directory", "unit_directory", "tenant_directory", "owner_directory", "vendor_directory", "work_order"}
	for _, key := range keys {
		if _, err = service.Run(ctx, testOrganization, key, nil); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
	assertCount(t, ctx, admin, "properties", 1)
	assertCount(t, ctx, admin, "units", 1)
	assertCount(t, ctx, admin, "people", 3)
	assertCount(t, ctx, admin, "work_orders", 1)
	assertCount(t, ctx, admin, "work_order_participants", 3)
	for _, key := range keys {
		if _, err = service.Run(ctx, testOrganization, key, nil); err != nil {
			t.Fatalf("idempotent %s: %v", key, err)
		}
	}
	assertCount(t, ctx, admin, "properties", 1)
	assertCount(t, ctx, admin, "work_orders", 1)
	runID, err := repo.CreateRun(ctx, testOrganization, "property_directory", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := repo.StorePage(ctx, runID, "property_directory", 1, []map[string]any{{"property_name": "missing id"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.MapRow(ctx, testOrganization, "property_directory", raw[0].ID, raw[0].Raw); err == nil {
		t.Fatal("invalid row mapped")
	}
	var rawCount, errorsCount int
	if err = admin.QueryRow(ctx, `SELECT count(*) FROM appfolio_report_rows WHERE id=$1`, raw[0].ID).Scan(&rawCount); err != nil {
		t.Fatal(err)
	}
	if err = admin.QueryRow(ctx, `SELECT count(*) FROM sync_errors WHERE row_id=$1`, raw[0].ID).Scan(&errorsCount); err != nil {
		t.Fatal(err)
	}
	if rawCount != 1 || errorsCount != 1 {
		t.Fatalf("raw=%d errors=%d", rawCount, errorsCount)
	}
	if _, err = repo.CreateRun(ctx, "00000000-0000-0000-0000-000000000099", "property_directory", nil); err == nil {
		t.Fatal("cross-organization insert bypassed RLS")
	}
}

func applyMigration(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string, ignoreFailure bool) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "migrations", name))
	if err != nil {
		t.Fatal(err)
	}
	connection, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Release()
	results, err := connection.Conn().PgConn().Exec(ctx, string(data)).ReadAll()
	if err != nil && !ignoreFailure {
		t.Fatal(err)
	}
	if !ignoreFailure {
		for _, result := range results {
			if result.Err != nil {
				t.Fatal(result.Err)
			}
		}
	}
}
func withCredentials(t *testing.T, raw, user, password string) string {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" {
		t.Fatal("TEST_DATABASE_URL must be a postgres:// URL")
	}
	parsed.User = url.UserPassword(user, password)
	return parsed.String()
}
func assertCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string, want int) {
	t.Helper()
	var got int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s count=%d want=%d", table, got, want)
	}
}
