package boxd_test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/boxd"
)

// It makes machine boxd-e2e (half a minute, a machine slot, a cent), so
// it runs only with BOXD_E2E=1, as make e2e sets.
func TestMachine(t *testing.T) {
	if os.Getenv("BOXD_E2E") == "" {
		t.Skip("set BOXD_E2E=1 to make a boxd machine; see make e2e")
	}
	ctx := t.Context()
	// A run that died halfway leaves boxd-e2e behind; start clean.
	if err := boxd.Remove(ctx, "boxd-e2e"); err != nil {
		t.Fatal(err)
	}

	m, err := boxd.Ensure(ctx, "boxd-e2e", boxd.Spec{Snapshot: "alel-base", TTL: "1h", Labels: map[string]string{"owner": "boxd-e2e"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := boxd.Remove(context.Background(), "boxd-e2e"); err != nil {
			t.Errorf("cleanup: %v; remove machine boxd-e2e by hand", err)
		}
	})
	assert.EqualText(t, m.Host(), "boxd-e2e.boxd")

	// A second Ensure finds the machine instead of making another.
	if err := m.Write(ctx, ".boxd-e2e/mark", "first\n"); err != nil {
		t.Fatal(err)
	}
	m, err = boxd.Ensure(ctx, "boxd-e2e", boxd.Spec{Snapshot: "alel-base", TTL: "1h", Labels: map[string]string{"owner": "boxd-e2e", "round": "2"}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.Exec(ctx, "/home/boxd", "cat .boxd-e2e/mark")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "first\n")

	// A login shell, in the given dir: mise's go is on PATH.
	out, err = m.Exec(ctx, "/home/boxd/alel", "pwd && command -v go")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "/home/boxd/alel\n/home/boxd/.local/share/mise/shims/go\n")

	if err := m.Write(ctx, ".boxd-e2e/it's here.txt", "a\n$HOME\n"); err != nil {
		t.Fatal(err)
	}
	out, err = m.Exec(ctx, "/home/boxd", `cat ".boxd-e2e/it's here.txt"`)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "a\n$HOME\n")

	// Read returns what Write put, through Open's machine too. A file
	// that is not there reads as empty.
	out, err = boxd.Open("boxd-e2e").Read(ctx, ".boxd-e2e/it's here.txt")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "a\n$HOME\n")
	out, err = m.Read(ctx, ".boxd-e2e/missing")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "")

	// A second Lock of a path waits until the first unlocks.
	unlock, err := m.Lock(ctx, ".boxd-e2e/lock")
	if err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() {
		unlock, err := m.Lock(ctx, ".boxd-e2e/lock")
		if err == nil {
			err = unlock()
		}
		second <- err
	}()
	select {
	case err := <-second:
		t.Fatalf("second Lock returned while the first held it: %v", err)
	case <-time.After(3 * time.Second):
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	// A Lock whose ctx ends frees the lock too.
	short, cancel := context.WithCancel(ctx)
	if _, err := m.Lock(short, ".boxd-e2e/lock"); err != nil {
		t.Fatal(err)
	}
	cancel()
	unlock, err = m.Lock(ctx, ".boxd-e2e/lock")
	if err != nil {
		t.Fatal(err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}

	info, err := m.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, "boxd-e2e  running")

	// The first Ensure labeled the new machine; the second added its
	// label to the machine it found.
	machines, err := boxd.List(ctx, boxd.Filter{Labels: map[string]string{"owner": "boxd-e2e", "round": "2"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(machines, boxd.Info{Name: "boxd-e2e", Status: "running"}) {
		t.Errorf("boxd-e2e not listed with both labels: %v", machines)
	}
	machines, err = boxd.List(ctx, boxd.Filter{Labels: map[string]string{"owner": "nobody"}})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(machines, func(i boxd.Info) bool { return i.Name == "boxd-e2e" }) {
		t.Errorf("boxd-e2e listed for owner=nobody: %v", machines)
	}

	if err := boxd.Remove(ctx, "boxd-e2e"); err != nil {
		t.Fatal(err)
	}
	machines, err = boxd.List(ctx, boxd.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(machines, func(i boxd.Info) bool { return i.Name == "boxd-e2e" }) {
		t.Errorf("boxd-e2e still listed after Remove")
	}

	// Removing a machine that's gone succeeds.
	if err := boxd.Remove(ctx, "boxd-e2e"); err != nil {
		t.Fatal(err)
	}
}
