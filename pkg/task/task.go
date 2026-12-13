// Package task composes named, cancelable tasks into sequential and parallel
// pipelines.
package task

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"

	"github.com/ibrhmkoz/alel/pkg/command"
)

// Task is a unit of work that writes its output to w.
type Task struct {
	Name string
	Run  func(ctx context.Context, w io.Writer) error
}

// Cmd wraps an external command as a Task.
func Cmd(name string, argv ...string) Task {
	return Task{
		Name: name,
		Run: func(ctx context.Context, w io.Writer) error {
			return command.Show(w, exec.CommandContext(ctx, argv[0], argv[1:]...))
		},
	}
}

// Sequence runs tasks one by one, streaming output and stopping on the first error.
// name may be empty.
func Sequence(name string, tasks ...Task) Task {
	return Task{
		Name: name,
		Run: func(ctx context.Context, w io.Writer) error {
			for _, t := range tasks {
				if t.Name != "" {
					_, _ = fmt.Fprintf(w, "== %s\n", t.Name)
				}
				if err := t.Run(ctx, w); err != nil {
					if t.Name != "" {
						return fmt.Errorf("%s: %w", t.Name, err)
					}
					return err
				}
			}
			return nil
		},
	}
}

// Parallel runs tasks concurrently and flushes each task's buffered output whole.
// name may be empty.
func Parallel(name string, tasks ...Task) Task {
	return Task{
		Name: name,
		Run: func(ctx context.Context, w io.Writer) error {
			var mu sync.Mutex
			var wg sync.WaitGroup
			var errs []error
			for _, t := range tasks {
				wg.Go(func() {
					var buf bytes.Buffer
					if t.Name != "" {
						_, _ = fmt.Fprintf(&buf, "== %s\n", t.Name)
					}
					err := t.Run(ctx, &buf)
					mu.Lock()
					defer mu.Unlock()
					_, _ = w.Write(buf.Bytes())
					if err != nil {
						if t.Name != "" {
							err = fmt.Errorf("%s: %w", t.Name, err)
						}
						errs = append(errs, err)
					}
				})
			}
			wg.Wait()
			return errors.Join(errs...)
		},
	}
}
