package rex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A deadline can end inside `rex run`, for example over a slow ssh. The
// kill then shows as "signal: killed". Start must report the deadline.
// This needs a rex that is slow, so the test puts a slow one on PATH.
func TestStartReportsTheDeadlineThatEndsInsideRexRun(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	s := &Session{server: Local(), id: "s1", label: "slow"}
	b, err := s.Start(ctx, "tab", dir, "sleep", "600")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Start = %v, want the deadline", err)
	}
	if b != nil {
		t.Errorf("Start returned a tab %v, but rex run never answered", b)
	}
}
