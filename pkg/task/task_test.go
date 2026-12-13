package task_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/task"
)

func TestSequenceRunsInOrderAndStopsOnError(t *testing.T) {
	var ran []string
	boom := errors.New("boom")

	p := task.Sequence("pipeline",
		task.Task{
			Name: "first",
			Run: func(_ context.Context, w io.Writer) error {
				ran = append(ran, "first")
				_, _ = fmt.Fprintln(w, "ok-1")
				return nil
			},
		},
		task.Task{
			Name: "second",
			Run: func(_ context.Context, w io.Writer) error {
				ran = append(ran, "second")
				_, _ = fmt.Fprintln(w, "fail-2")
				return boom
			},
		},
		task.Task{
			Name: "third",
			Run: func(_ context.Context, _ io.Writer) error {
				ran = append(ran, "third")
				return nil
			},
		},
	)

	var out bytes.Buffer
	err := p.Run(t.Context(), &out)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	assert.EqualText(t, err.Error(), "second: boom")
	assert.EqualText(t, out.String(), `
		== first
		ok-1
		== second
		fail-2
	`)
	if len(ran) != 2 || ran[0] != "first" || ran[1] != "second" {
		t.Fatalf("ran = %v, want [first second]", ran)
	}
}

func TestSequenceUnnamedTaskOmitsHeaderAndPrefix(t *testing.T) {
	boom := errors.New("plain")
	p := task.Sequence("pipeline",
		task.Task{
			Run: func(_ context.Context, w io.Writer) error {
				_, _ = fmt.Fprintln(w, "body")
				return boom
			},
		},
	)

	var out bytes.Buffer
	err := p.Run(t.Context(), &out)
	assert.EqualText(t, err.Error(), "plain")
	assert.EqualText(t, out.String(), "body")
}

func TestParallelBuffersOutputAndJoinsErrors(t *testing.T) {
	errA := errors.New("err-a")
	errB := errors.New("err-b")

	// Use a barrier so both goroutines truly run concurrently and interleave
	// writes if output were not buffered.
	ready := make(chan struct{})
	p := task.Parallel("pipeline",
		task.Task{
			Name: "alpha",
			Run: func(_ context.Context, w io.Writer) error {
				_, _ = fmt.Fprintln(w, "a-1")
				ready <- struct{}{}
				_, _ = fmt.Fprintln(w, "a-2")
				return errA
			},
		},
		task.Task{
			Name: "beta",
			Run: func(_ context.Context, w io.Writer) error {
				<-ready
				_, _ = fmt.Fprintln(w, "b-1")
				_, _ = fmt.Fprintln(w, "b-2")
				return nil
			},
		},
		task.Task{
			Run: func(_ context.Context, w io.Writer) error {
				_, _ = fmt.Fprintln(w, "unnamed")
				return errB
			},
		},
	)

	var out bytes.Buffer
	err := p.Run(t.Context(), &out)
	if !errors.Is(err, errA) || !errors.Is(err, errB) {
		t.Fatalf("err = %v, want both errA and errB", err)
	}
	if !strings.Contains(err.Error(), "alpha: err-a") {
		t.Fatalf("err = %q, want named prefix for alpha", err.Error())
	}
	if strings.Contains(err.Error(), "beta") {
		t.Fatalf("err = %q, passing task beta must not appear in error", err.Error())
	}
	if strings.Contains(err.Error(), ": err-b") {
		t.Fatalf("err = %q, unnamed task should not have prefix", err.Error())
	}

	got := out.String()
	// Each task's block must appear intact, never interleaved.
	if !strings.Contains(got, "== alpha\na-1\na-2\n") {
		t.Fatalf("alpha block interleaved or missing:\n%s", got)
	}
	if !strings.Contains(got, "== beta\nb-1\nb-2\n") {
		t.Fatalf("beta block interleaved or missing:\n%s", got)
	}
	if !strings.Contains(got, "unnamed\n") || strings.Contains(got, "== \n") {
		t.Fatalf("unnamed block formatting wrong:\n%s", got)
	}
}

func TestCmdRunsExternalCommand(t *testing.T) {
	var out bytes.Buffer
	okTask := task.Cmd("greet", "sh", "-c", "echo hello")
	if okTask.Name != "greet" {
		t.Fatalf("Name = %q, want greet", okTask.Name)
	}
	if err := okTask.Run(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out.String(), "hello")

	out.Reset()
	failTask := task.Cmd("fail", "sh", "-c", "echo oops >&2; exit 2")
	err := failTask.Run(t.Context(), &out)
	if err == nil {
		t.Fatal("expected error from failing command")
	}
	assert.EqualText(t, out.String(), "oops")
}
