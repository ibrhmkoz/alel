package mutate_test

import (
	"runtime"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/internal/mutate/kill"

	"github.com/ibrhmkoz/alel/internal/mutate"
)

// A package variable's initializer runs in every test, so a test reaches
// it without reaching any function. A mutant there is killed by the test
// that checks the variable, though no function holds it.
func TestSelectRunsEveryTestAgainstAMutantInAPackageVariable(t *testing.T) {
	t.Parallel()
	dir := writeModule(t, map[string]string{
		"go.mod": "module fixture\n\ngo 1.27\n",
		"limit.go": `package limit

var Limit = 10 - 3

func Double(n int) int { return n * 2 }
`,
		"limit_test.go": `package limit

import "testing"

func TestLimit(t *testing.T) {
	if Limit != 7 {
		t.Fatal(Limit)
	}
}

func TestDouble(t *testing.T) {
	if Double(2) != 4 {
		t.Fatal("double")
	}
}
`,
	})
	r := mutate.Runner{
		Workers:      min(2, runtime.NumCPU()),
		BaselineRuns: 1,
		Schemata:     true,
		Select:       true,
		Kill:         kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true},
	}
	m, err := r.Run(t.Context(), dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	verdicts := m.Verdicts()
	onLine3 := 0
	for _, mu := range m.Mutants {
		if mu.Line != 3 {
			continue
		}
		onLine3++
		if verdicts[mu.ID] != "killed" {
			t.Errorf("M%d on line 3: %s, want killed", mu.ID, verdicts[mu.ID])
		}
	}
	if onLine3 == 0 {
		t.Fatal("no mutant on line 3")
	}
}
