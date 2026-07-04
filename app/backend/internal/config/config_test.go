package config

import "testing"

func TestLoadValidatesSecretsAndPageSize(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("APP_MANAGER_TOKEN", "manager-token-at-least-24")
	t.Setenv("APP_STAFF_TOKEN", "staff-token-at-least-24--")
	t.Setenv("APPFOLIO_PAGE_SIZE", "5001")
	if _, err := Load(); err == nil {
		t.Fatal("oversize page accepted")
	}
	t.Setenv("APPFOLIO_PAGE_SIZE", "5000")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PageSize != 5000 || cfg.OrganizationID == "" {
		t.Fatalf("cfg=%+v", cfg)
	}
}

func TestSavedUUIDEnvironmentMapping(t *testing.T) {
	t.Setenv("APPFOLIO_SAVED_URGENT_WO_UUID", "abc")
	if got := savedReportUUIDs()["urgent_wo"]; got != "abc" {
		t.Fatalf("uuid=%q", got)
	}
}
