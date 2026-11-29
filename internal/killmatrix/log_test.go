package killmatrix_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/ibrhmkoz/allele/internal/killmatrix"
)

// overlapWriter notes whether a write ever began before the last one ended;
// each write holds on long enough for a concurrent one to arrive.
type overlapWriter struct {
	inFlight   atomic.Int32
	overlapped atomic.Bool
}

func (w *overlapWriter) Write(p []byte) (int, error) {
	if w.inFlight.Add(1) > 1 {
		w.overlapped.Store(true)
	}
	time.Sleep(time.Millisecond)
	w.inFlight.Add(-1)
	return len(p), nil
}

// Packages run side by side, and Log is often a bytes.Buffer or a file that
// is not safe for concurrent writes.
func TestRunWritesLogOneLineAtATime(t *testing.T) {
	t.Parallel()
	w := &overlapWriter{}
	r := killmatrix.Runner{Workers: 4, BaselineRuns: 1, Schemata: true, Log: w}
	if _, err := r.Run(t.Context(), "testdata", "./discount", "./table", "./loop", "./batch"); err != nil {
		t.Fatal(err)
	}
	if w.overlapped.Load() {
		t.Error("two writes to Log overlapped")
	}
}
