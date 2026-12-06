package kill

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

func out(names ...string) []byte {
	var b strings.Builder
	for _, n := range names {
		verdict := "PASS"
		if after, ok := strings.CutPrefix(n, "!"); ok {
			n, verdict = after, "FAIL"
		}
		fmt.Fprintf(&b, "\x16--- %s: %s (0.00s)\n", verdict, n)
	}
	return []byte(b.String())
}

func TestTopFailed(t *testing.T) {
	g := topGroup{name: "TestA", leaves: []killmatrix.Test{{Name: "TestA/x"}, {Name: "TestA/y"}}}
	for _, c := range []struct {
		out  []byte
		want bool
	}{
		{out("TestA/x", "TestA/y", "TestA"), false},
		{out("TestA/x", "!TestA/y"), true},
		{out("!TestA"), true},
		{out("TestB", "!TestC"), false},
		{nil, false},
	} {
		if got := topFailed(g, gotest.Parse(c.out, false, false)); got != c.want {
			t.Errorf("%q: topFailed %v, want %v", c.out, got, c.want)
		}
	}
}

func TestMakeBatchesGroupsFastTestsAndLeavesSlowOnesAlone(t *testing.T) {
	t.Parallel()
	groups := []topGroup{
		{name: "Fast1", baseMS: 1}, {name: "Fast2", baseMS: 2},
		{name: "Slow", baseMS: 50},
		{name: "Fast3", baseMS: 3},
		{name: "JustUnder", baseMS: 49.9},
	}
	var got []string
	for _, batch := range makeBatches(groups) {
		var names []string
		for _, g := range batch {
			names = append(names, g.name)
		}
		got = append(got, strings.Join(names, "+"))
	}
	if want := "Fast1+Fast2, Slow, Fast3+JustUnder"; strings.Join(got, ", ") != want {
		t.Errorf("batches = %s, want %s", strings.Join(got, ", "), want)
	}
}

func TestMakeBatchesCapsABatchAtThirtyTwo(t *testing.T) {
	t.Parallel()
	var groups []topGroup
	for i := range 70 {
		groups = append(groups, topGroup{name: fmt.Sprintf("T%02d", i), baseMS: 1})
	}
	var sizes []int
	for _, batch := range makeBatches(groups) {
		sizes = append(sizes, len(batch))
	}
	if want := fmt.Sprint([]int{32, 32, 6}); fmt.Sprint(sizes) != want {
		t.Errorf("batch sizes = %v, want %s", sizes, want)
	}
	if makeBatches(nil) != nil {
		t.Error("no groups make a batch")
	}
}

func TestLimitIsBaselineTimesFactorPlusPad(t *testing.T) {
	t.Parallel()
	r := Runner{TimeoutFactor: 3, TimeoutPad: time.Second}
	if got, want := r.limit(100), 1300*time.Millisecond; got != want {
		t.Errorf("limit(100) = %v, want %v", got, want)
	}
	if got, want := r.recheckLimit(100), 3900*time.Millisecond; got != want {
		t.Errorf("recheckLimit(100) = %v, want %v", got, want)
	}
}

func TestABudgetRunsOutAfterItsLimit(t *testing.T) {
	t.Parallel()
	b := NewBudget(10 * time.Second)
	if !b.allowRecheck(4 * time.Second) {
		t.Error("4s of 10s is refused")
	}
	if !b.allowRecheck(5 * time.Second) {
		t.Error("9s of 10s is refused")
	}
	if b.allowRecheck(time.Second) {
		t.Error("10s of 10s is allowed")
	}
	if b.allowRecheck(time.Second) {
		t.Error("11s of 10s is allowed")
	}
	if got := b.Unrechecked(); got != 2 {
		t.Errorf("Unrechecked() = %d, want 2", got)
	}
}

func TestANilBudgetOrOneWithoutALimitNeverRunsOut(t *testing.T) {
	t.Parallel()
	var none *Budget
	if !none.allowRecheck(time.Hour) || none.Unrechecked() != 0 {
		t.Error("a nil budget ran out")
	}
	for _, limit := range []time.Duration{0, -time.Second} {
		b := NewBudget(limit)
		if !b.allowRecheck(time.Hour) || b.Unrechecked() != 0 {
			t.Errorf("a budget of %v ran out", limit)
		}
	}
}
