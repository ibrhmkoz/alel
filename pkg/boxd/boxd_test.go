package boxd_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/boxd"
)

func TestHostNames(t *testing.T) {
	assert.EqualText(t, boxd.Host("feat-a"), "feat-a.boxd")

	name, ok := boxd.NameOf("feat-a.boxd")
	if !ok || name != "feat-a" {
		t.Errorf(`NameOf("feat-a.boxd") = %q, %v`, name, ok)
	}
	if _, ok := boxd.NameOf("studio"); ok {
		t.Error(`NameOf("studio") found a machine`)
	}
}

// It makes machine boxd-e2e (half a minute, a machine slot, a cent), so
// it runs only with BOXD_E2E=1, as make e2e sets.
func TestMachine(t *testing.T) {
	if os.Getenv("BOXD_E2E") == "" {
		t.Skip("set BOXD_E2E=1 to make a boxd machine; see make e2e")
	}
	ctx := t.Context()
	// A run that died halfway leaves boxd-e2e behind; start clean.
	ms, err := boxd.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.Name() == "boxd-e2e" {
			if err := m.Remove(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}

	m, err := boxd.Ensure(ctx, "boxd-e2e", "alel-base", "1h")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Remove(context.Background()); err != nil {
			t.Errorf("cleanup: %v; remove machine boxd-e2e by hand", err)
		}
	})

	// A second Ensure finds the machine instead of making another.
	if err := m.Write(ctx, ".boxd-e2e/mark", "first\n"); err != nil {
		t.Fatal(err)
	}
	m, err = boxd.Ensure(ctx, "boxd-e2e", "alel-base", "1h")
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

	ms, err = boxd.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(ms, func(o *boxd.Machine) bool { return o.Name() == "boxd-e2e" && o.Status() == "running" }) {
		t.Errorf("boxd-e2e not listed as running")
	}

	if err := m.Remove(ctx); err != nil {
		t.Fatal(err)
	}
	ms, err = boxd.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(ms, func(o *boxd.Machine) bool { return o.Name() == "boxd-e2e" }) {
		t.Errorf("boxd-e2e still listed after Remove")
	}
}
