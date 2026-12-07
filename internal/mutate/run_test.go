package mutate_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/internal/mutate"
	"github.com/ibrhmkoz/alel/pkg/kill"
	"github.com/ibrhmkoz/alel/pkg/schemata"
)

func TestRunFailsWhenPackagesCannotBeLoaded(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no go command to list them
	r := mutate.Runner{Workers: 1, BaselineRuns: 1}
	if _, err := r.Run(t.Context(), "testdata", "./discount"); err == nil {
		t.Fatal("Run succeeded without a go command")
	}
}

func TestRunLeavesNoWorkDirectoryBehind(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	r := mutate.Runner{Workers: 1, BaselineRuns: 1, Schema: &mutate.Schema{}, Kill: kill.Policy{TimeoutPad: 500 * time.Millisecond}}
	if _, err := r.Run(t.Context(), "testdata", "./discount"); err != nil {
		t.Fatal(err)
	}
	left, err := filepath.Glob(filepath.Join(tmp, "killmatrix*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("directories left after Run: %v", left)
	}
}

func TestAPackageThatFailsNamesItself(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := mutate.Runner{Workers: 1, BaselineRuns: 1, Log: &cancelOnMatch{substr: "top-level tests", cancel: cancel}}
	_, err := r.Run(ctx, "testdata", "./discount")
	if err == nil {
		t.Fatal("Run succeeded after its context ended")
	}
	if !strings.HasPrefix(err.Error(), "fixture/discount: ") {
		t.Errorf("error = %q, want it to start with the package path", err)
	}
}

// The last mutant is done, then the context ends: settling the open kills fails.
func TestRunFailsWhenTheContextEndsWhileSettling(t *testing.T) {
	// testdata/load keys its marker files by the process; leave none behind.
	t.Cleanup(func() {
		markers, _ := filepath.Glob(filepath.Join(os.TempDir(), fmt.Sprintf("killmatrix-load-%d*", os.Getpid())))
		for _, m := range markers {
			_ = os.Remove(m)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := mutate.Runner{
		Workers: 1, BaselineRuns: 1, Schema: &mutate.Schema{Env: schemata.Env{Active: "ALEL"}},
		Kill: kill.Policy{Confirm: true, TimeoutPad: 500 * time.Millisecond},
		Log:  &cancelOnMatch{substr: "M7 done", cancel: cancel},
	}
	if _, err := r.Run(ctx, "testdata", "./load"); err == nil {
		t.Fatal("Run succeeded after its context ended during settling")
	}
}
