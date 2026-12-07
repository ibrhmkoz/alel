package mutate_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/mutate"
)

// overlapWriter notes whether a write began before the last one ended.
// Each write waits long enough for a concurrent one to arrive.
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

func TestRunWritesLogOneLineAtATime(t *testing.T) {
	// Log is often a bytes.Buffer or a file, which is not safe for concurrent writes.
	t.Parallel()
	w := &overlapWriter{}
	r := mutate.Runner{Workers: 4, BaselineRuns: 1, Schema: &mutate.Schema{}, Log: w}
	if _, err := r.Run(t.Context(), "testdata", "./discount", "./table", "./loop", "./batch"); err != nil {
		t.Fatal(err)
	}
	if w.overlapped.Load() {
		t.Error("two writes to Log overlapped")
	}
}
