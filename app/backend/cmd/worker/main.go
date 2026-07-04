package main

import "log/slog"

func main() {
	// The MVP API executes manual jobs synchronously after creating an immutable run.
	// This binary is the deployment boundary for scheduled/queued execution in Phase 2.
	slog.Info("worker ready; scheduled execution is disabled by default")
	select {}
}
