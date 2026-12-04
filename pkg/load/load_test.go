package load_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/load"
	"github.com/ibrhmkoz/alel/pkg/ndjson"
)

var errAtZero = errors.New("counter is at zero")

// counter goes up and down, but never below zero.
type counter struct {
	mu sync.Mutex
	n  int
}

func (c *counter) increase(context.Context) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	return c.n, nil
}

func (c *counter) decrease(context.Context) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == 0 {
		return nil, errAtZero
	}
	c.n--
	return c.n, nil
}

// Each test runs in a synctest bubble. Time is fake and moves only when
// every goroutine waits. So a call that sleeps 1s takes exactly 1s.

func TestHistoryRecordsEachCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		history := load.NewHistory(&out)
		c := &counter{}
		time.Sleep(time.Second)
		n, err := history.Do(t.Context(), 7, load.Call{Command: "increase", Args: []string{"by", "1"}, Run: func(ctx context.Context) (any, error) {
			time.Sleep(2 * time.Second)
			return c.increase(ctx)
		}})
		if err != nil {
			t.Fatal(err)
		}
		assert.EqualText(t, fmt.Sprint(n), "1")
		if _, err := history.Do(t.Context(), 8, load.Call{Command: "decrease", Run: c.decrease}); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Do(t.Context(), 8, load.Call{Command: "decrease", Run: c.decrease}); !errors.Is(err, errAtZero) {
			t.Errorf("Do = %v, want %v", err, errAtZero)
		}
		if err := history.Err(); err != nil {
			t.Fatal(err)
		}
		assert.EqualText(t, out.String(), `{"process":7,"command":"increase","args":["by","1"],"start_ns":1000000000,"end_ns":3000000000,"output":1}
{"process":8,"command":"decrease","start_ns":3000000000,"end_ns":3000000000,"output":0}
{"process":8,"command":"decrease","start_ns":3000000000,"end_ns":3000000000,"error":"counter is at zero"}
`)
	})
}

func TestHistoryKeepsTheFirstWriteError(t *testing.T) {
	w := &failingWriter{errs: []error{errors.New("disk full"), errors.New("disk gone")}}
	history := load.NewHistory(w)
	call := load.Call{Command: "c", Run: func(context.Context) (any, error) { return "<a>", nil }}
	out, err := history.Do(t.Context(), 0, call)
	if err != nil || out != "<a>" {
		t.Errorf("Do = %v, %v, want <a>, nil", out, err)
	}
	// A broken history still returns what the call returns. It keeps its
	// first error, even when a later output fails to encode.
	_, err = history.Do(t.Context(), 0, load.Call{Command: "c", Run: func(context.Context) (any, error) { return func() {}, errAtZero }})
	if !errors.Is(err, errAtZero) {
		t.Errorf("Do = %v, want %v", err, errAtZero)
	}
	assert.EqualText(t, fmt.Sprint(history.Err()), "disk full")
	if w.calls != 1 {
		t.Errorf("%d writes, want 1: a broken history writes no more", w.calls)
	}
}

func TestHistoryFailsOnOutputItCantEncode(t *testing.T) {
	var out bytes.Buffer
	history := load.NewHistory(&out)
	call := load.Call{Command: "c", Run: func(context.Context) (any, error) { return func() {}, nil }}
	if _, err := history.Do(t.Context(), 0, call); err != nil {
		t.Fatal(err)
	}
	if history.Err() == nil {
		t.Error("Err = nil for a func output")
	}
	assert.EqualText(t, out.String(), "")
}

// failingWriter fails each write with the next of errs, then with the
// last.
type failingWriter struct {
	errs  []error
	calls int
}

func (w *failingWriter) Write([]byte) (int, error) {
	err := w.errs[min(w.calls, len(w.errs)-1)]
	w.calls++
	return 0, err
}

func TestHistoryWritesNoHTMLEscapes(t *testing.T) {
	var out bytes.Buffer
	history := load.NewHistory(&out)
	if _, err := history.Do(t.Context(), 0, load.Call{Command: "c", Run: func(context.Context) (any, error) { return "<a> & b", nil }}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"output":"<a> & b"`) {
		t.Errorf("history escapes HTML: %s", out.String())
	}
}

func TestWorkersRunClosedLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		history := load.NewHistory(&out)
		slow := load.Command{Weight: 1, Draw: func(*rand.Rand) load.Call {
			return load.Call{Command: "slow", Run: func(context.Context) (any, error) {
				time.Sleep(time.Second)
				return nil, nil
			}}
		}}
		start := time.Now()
		err := load.Workers{History: history, Count: 3, Calls: 4, Process: 10, Pause: 500 * time.Millisecond, Commands: []load.Command{slow}}.Run(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		// Each worker makes 4 calls of 1s, one after another, with a
		// 0.5s pause after each.
		if took := time.Since(start); took != 6*time.Second {
			t.Errorf("run took %v, want 6s", took)
		}
		records, err := ndjson.Decode[load.Record](&out)
		if err != nil {
			t.Fatal(err)
		}
		calls := map[int]int{}
		for _, r := range records {
			calls[r.Process]++
		}
		assert.EqualText(t, fmt.Sprint(calls), "map[10:4 11:4 12:4]")
	})
}

func TestWorkersDrawBySeedAndWeight(t *testing.T) {
	draws := func(seed uint64) string {
		var out bytes.Buffer
		history := load.NewHistory(&out)
		command := func(name string, weight int) load.Command {
			return load.Command{Weight: weight, Draw: func(r *rand.Rand) load.Call {
				arg := fmt.Sprint(r.IntN(100))
				return load.Call{Command: name, Args: []string{arg}, Run: func(context.Context) (any, error) { return nil, nil }}
			}}
		}
		err := load.Workers{History: history, Count: 1, Calls: 400, Seed: seed, Commands: []load.Command{command("never", 0), command("a", 3), command("b", 1), command("c", 1)}}.Run(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		records, err := ndjson.Decode[load.Record](&out)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		counts := map[string]int{}
		for _, r := range records {
			counts[r.Command]++
			fmt.Fprintf(&b, "%s%s ", r.Command, r.Args[0])
		}
		if counts["never"] != 0 || counts["a"] < 200 || counts["a"] > 280 || counts["b"] < 50 || counts["c"] < 50 {
			t.Errorf("counts %v, want about 240 a, 80 b and 80 c", counts)
		}
		return b.String()
	}
	first, again, other := draws(1), draws(1), draws(2)
	if first != again {
		t.Error("the same seed drew different calls")
	}
	if first == other {
		t.Error("different seeds drew the same calls")
	}
}

func TestWorkersRejectBadWeights(t *testing.T) {
	none := load.Workers{Count: 1, Calls: 1, Commands: []load.Command{{Weight: 0}}}
	assert.EqualText(t, fmt.Sprint(none.Run(t.Context())), "load: no command has weight")
	negative := load.Workers{Count: 1, Calls: 1, Commands: []load.Command{{Weight: 2}, {Weight: -1}}}
	assert.EqualText(t, fmt.Sprint(negative.Run(t.Context())), "load: weight -1, want 0 or more")
}

func TestWorkersStopWhenCtxEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		history := load.NewHistory(&bytes.Buffer{})
		ctx, cancel := context.WithTimeout(t.Context(), 2500*time.Millisecond)
		defer cancel()
		calls := 0
		tick := load.Command{Weight: 1, Draw: func(*rand.Rand) load.Call {
			calls++
			return load.Call{Command: "tick", Run: func(context.Context) (any, error) { return nil, nil }}
		}}
		err := load.Workers{History: history, Count: 1, Calls: 100, Pause: time.Second, Commands: []load.Command{tick}}.Run(ctx)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Run = %v, want the deadline", err)
		}
		if calls != 3 {
			t.Errorf("%d calls, want 3", calls)
		}
	})
}

func TestWorkersReportAWriteError(t *testing.T) {
	history := load.NewHistory(&failingWriter{errs: []error{errors.New("disk full")}})
	tick := load.Command{Weight: 1, Draw: func(*rand.Rand) load.Call {
		return load.Call{Command: "tick", Run: func(context.Context) (any, error) { return nil, nil }}
	}}
	err := load.Workers{History: history, Count: 1, Calls: 1, Commands: []load.Command{tick}}.Run(t.Context())
	assert.EqualText(t, fmt.Sprint(err), "load: write history: disk full")
}

func TestRecordBefore(t *testing.T) {
	a := load.Record{Start: 0, End: 10}
	if !a.Before(load.Record{Start: 11, End: 12}) {
		t.Error("a call that starts after a returns is not after a")
	}
	if a.Before(load.Record{Start: 10, End: 12}) {
		t.Error("a call that starts as a returns is after a")
	}
}

func TestRecordOverlaps(t *testing.T) {
	r := load.Record{Start: 10, End: 20}
	for _, c := range []struct {
		start, end int64
		want       bool
	}{
		{0, 9, false}, {0, 10, true}, {12, 15, true}, {20, 30, true}, {21, 30, false}, {0, 30, true},
	} {
		if got := r.Overlaps(c.start, c.end); got != c.want {
			t.Errorf("[10, 20].Overlaps(%d, %d) = %v, want %v", c.start, c.end, got, c.want)
		}
	}
}

func TestSummarize(t *testing.T) {
	ms := int64(time.Millisecond)
	records := []load.Record{
		{Command: "run", Start: 0, End: 30 * ms},
		{Command: "ls", Start: 0, End: 5 * ms},
		{Command: "run", Start: 10 * ms, End: 20 * ms, Error: "boom"},
		{Command: "run", Start: 0, End: 50 * ms},
	}
	for range 10 {
		records = append(records, load.Record{Command: "up", Start: 0, End: 60 * ms})
	}
	assert.Prints(t, load.Summarize(records), `
		run   3 calls  1 errors  p50 30ms  p99 50ms  max 50ms
		ls    1 calls  0 errors  p50 5ms  p99 5ms  max 5ms
		up   10 calls  0 errors  p50 60ms  p99 60ms  max 60ms
	`)
}
