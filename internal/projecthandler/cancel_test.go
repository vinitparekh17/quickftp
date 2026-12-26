//go:build !windows

package projecthandler

import (
	"context"
	"testing"
	"time"
)

func TestCancelledBuildStopsItsChildProcesses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	cmd, err := buildCommand(ctx, t.TempDir(), "sleep 20; echo done")
	if err != nil {
		t.Fatal(err)
	}
	streamLogs(cmd, func(string, string) {})
	start := time.Now()
	if err := cmd.Run(); err == nil {
		t.Fatal("cancelled build reported success")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cancel took %v", elapsed)
	}
}
