package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvPreservesProcessEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("FROM_FILE=loaded\nPRESERVED=file-value\nQUOTED=\"quoted value\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PRESERVED", "process-value")
	t.Setenv("FROM_FILE", "")
	_ = os.Unsetenv("FROM_FILE")
	_ = os.Unsetenv("QUOTED")
	t.Cleanup(func() { _ = os.Unsetenv("FROM_FILE"); _ = os.Unsetenv("QUOTED") })

	if err := LoadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("FROM_FILE") != "loaded" || os.Getenv("PRESERVED") != "process-value" || os.Getenv("QUOTED") != "quoted value" {
		t.Fatalf("unexpected values: FROM_FILE=%q PRESERVED=%q QUOTED=%q", os.Getenv("FROM_FILE"), os.Getenv("PRESERVED"), os.Getenv("QUOTED"))
	}
}
