package reports

import (
	"github.com/example/appfolio-ai-assistant/backend/internal/config"
	"testing"
)

func TestSavedRejectsFilters(t *testing.T) {
	r := DefaultRegistry(config.Config{SavedReportUUIDs: map[string]string{"urgent_wo": "abc"}})
	if _, _, err := r.Resolve("urgent_wo", map[string]any{"status": "open"}); err == nil {
		t.Fatal("saved report accepted runtime filters")
	}
}
func TestStandardAllowList(t *testing.T) {
	r := DefaultRegistry(config.Config{})
	d, p, err := r.Resolve("work_order", map[string]any{"work_order_statuses": []string{"open"}})
	if err != nil || d.Kind != Standard || p["work_order_statuses"] == nil {
		t.Fatalf("unexpected resolution: %#v %#v %v", d, p, err)
	}
	if _, _, err = r.Resolve("work_order", map[string]any{"secret": "x"}); err == nil {
		t.Fatal("unknown filter accepted")
	}
}
