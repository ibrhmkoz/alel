// Package load runs calls from several workers at once and writes each
// call to a history, one line of JSON per call. Checks read the history
// later: properties, metamorphic relations, linearizability.
//
// Workers run closed loop. Each makes a call, waits for it, then makes
// the next. So slow calls, such as making a VM, never pile up.
//
//	history := load.NewHistory(file)
//	err := load.Workers{History: history, Count: 3, Calls: 10, Seed: 1, Commands: commands}.Run(ctx)
package load

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
)

// Call is one command with its arguments drawn, ready to run.
type Call struct {
	Command string
	Args    []string
	// Run returns what the call printed. The history stores it as JSON.
	Run func(ctx context.Context) (any, error)
}

// Record is one call as the history stores it. Start and End count
// from the history's start, in nanoseconds, on the monotonic clock.
type Record struct {
	Process int             `json:"process"`
	Command string          `json:"command"`
	Args    []string        `json:"args,omitempty"`
	Start   int64           `json:"start_ns"`
	End     int64           `json:"end_ns"`
	Output  json.RawMessage `json:"output,omitempty"`
	Error   string          `json:"error,omitempty"`
}

// Before reports whether r returned before o started.
func (r Record) Before(o Record) bool { return r.End < o.Start }

// Overlaps reports whether r ran at some point in [start, end].
func (r Record) Overlaps(start, end int64) bool { return r.Start <= end && r.End >= start }

// History writes calls to w as they return.
type History struct {
	mu    sync.Mutex
	enc   *json.Encoder
	start time.Time
	err   error
}

func NewHistory(w io.Writer) *History {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &History{enc: enc, start: time.Now()}
}

// Do runs call as process and writes it to the history. It returns what
// call returns.
func (h *History) Do(ctx context.Context, process int, call Call) (any, error) {
	start := time.Since(h.start)
	out, err := call.Run(ctx)
	end := time.Since(h.start)
	r := Record{Process: process, Command: call.Command, Args: call.Args, Start: start.Nanoseconds(), End: end.Nanoseconds()}
	if err != nil {
		r.Error = err.Error()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err != nil {
		return out, err
	}
	if out != nil {
		r.Output, h.err = marshal(out)
	}
	if h.err == nil {
		h.err = h.enc.Encode(r)
	}
	return out, err
}

// marshal is json.Marshal without HTML escapes, so "<" stays "<".
func marshal(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// Err is the first error writing the history, if any.
func (h *History) Err() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.err
}

// Command draws calls. Weight is its share against the others.
type Command struct {
	Weight int
	Draw   func(r *rand.Rand) Call
}

// Workers is a group of workers that make calls at once.
type Workers struct {
	History *History
	Count   int // workers
	Calls   int // calls per worker
	// Process is the first worker's process ID. Worker i gets
	// Process+i. Give groups that run together distinct IDs.
	Process int
	// Seed seeds worker i's draws with (Seed, i). The same seed draws the
	// same calls.
	Seed uint64
	// Pause is how long a worker waits after each call.
	Pause    time.Duration
	Commands []Command
}

// Run runs the workers until each made its calls, or ctx ends. A call's
// error goes to the history. It doesn't stop the run.
func (w Workers) Run(ctx context.Context) error {
	total := 0
	for _, c := range w.Commands {
		if c.Weight < 0 {
			return fmt.Errorf("load: weight %d, want 0 or more", c.Weight)
		}
		total += c.Weight
	}
	if total == 0 {
		return fmt.Errorf("load: no command has weight")
	}
	var wg sync.WaitGroup
	for i := range w.Count {
		r := rand.New(rand.NewPCG(w.Seed, uint64(i)))
		wg.Go(func() {
			for range w.Calls {
				if ctx.Err() != nil {
					return
				}
				call := w.Commands[pick(r, w.Commands, total)].Draw(r)
				_, _ = w.History.Do(ctx, w.Process+i, call)
				select {
				case <-ctx.Done():
				case <-time.After(w.Pause):
				}
			}
		})
	}
	wg.Wait()
	if err := w.History.Err(); err != nil {
		return fmt.Errorf("load: write history: %w", err)
	}
	return ctx.Err()
}

// pick draws a command by weight. total is the sum of the weights.
func pick(r *rand.Rand, commands []Command, total int) int {
	n := r.IntN(total)
	for i, c := range commands {
		if n < c.Weight {
			return i
		}
		n -= c.Weight
	}
	panic("load: weights sum to more than total")
}

// Report is each command's calls, errors and latencies.
type Report []Stat

type Stat struct {
	Command       string
	Calls, Errors int
	P50, P99, Max time.Duration
}

// Summarize builds a Report from records, one Stat per command, in the
// order each command first shows up.
func Summarize(records []Record) Report {
	var report Report
	latencies := map[string][]time.Duration{}
	for _, r := range records {
		if _, ok := latencies[r.Command]; !ok {
			report = append(report, Stat{Command: r.Command})
		}
		latencies[r.Command] = append(latencies[r.Command], time.Duration(r.End-r.Start))
		i := slices.IndexFunc(report, func(s Stat) bool { return s.Command == r.Command })
		report[i].Calls++
		if r.Error != "" {
			report[i].Errors++
		}
	}
	for i := range report {
		sorted := latencies[report[i].Command]
		slices.Sort(sorted)
		report[i].P50 = percentile(sorted, 50)
		report[i].P99 = percentile(sorted, 99)
		report[i].Max = percentile(sorted, 100)
	}
	return report
}

// percentile is the nearest-rank percentile of sorted: the smallest
// latency that p percent of the calls didn't exceed.
func percentile(sorted []time.Duration, p float64) time.Duration {
	rank := int(math.Ceil(p / 100 * float64(len(sorted))))
	return sorted[max(rank, 1)-1]
}

// String lines the commands up in a table, one row each.
func (r Report) String() string {
	nameWidth, callsWidth := 0, 0
	for _, s := range r {
		nameWidth = max(nameWidth, len(s.Command))
		callsWidth = max(callsWidth, len(fmt.Sprint(s.Calls)))
	}
	var b strings.Builder
	for _, s := range r {
		fmt.Fprintf(&b, "%-*s  %*d calls  %d errors  p50 %v  p99 %v  max %v\n",
			nameWidth, s.Command, callsWidth, s.Calls, s.Errors, s.P50, s.P99, s.Max)
	}
	return b.String()
}
