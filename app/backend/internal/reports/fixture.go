package reports

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed fixtures/*.json
var fixtureFiles embed.FS

type FixtureRunner struct{}

func (FixtureRunner) Run(ctx context.Context, runID string, d Definition, _ map[string]any, consume func(int, Page) error) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	data, err := fixtureFiles.ReadFile("fixtures/" + d.Key + ".json")
	if err != nil {
		return fmt.Errorf("fixture for %s: %w", d.Key, err)
	}
	var rows []map[string]any
	if err = json.Unmarshal(data, &rows); err != nil {
		return err
	}
	return consume(1, Page{Results: rows})
}
