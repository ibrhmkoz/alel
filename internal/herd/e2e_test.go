package herd_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// TestOnARealVM runs herd against real boxd, Rex and ssh: herd only
// composes those commands, so a fake of them would test the fake. It
// makes a VM from allele-base (about a minute, one of the org's machine
// slots, a cent of credit), so it runs only with HERD_E2E=1:
//
//	make herd-e2e
func TestOnARealVM(t *testing.T) {
	if os.Getenv("HERD_E2E") == "" {
		t.Skip("set HERD_E2E=1 to make a boxd VM; see make herd-e2e")
	}
	name := fmt.Sprintf("herd-e2e-%d", time.Now().Unix()%1_000_000)
	h := &herd.Herd{
		Snapshot: "allele-base", TTL: "1h", Dir: "/home/boxd/allele",
		Files: []herd.File{{Path: ".herd-e2e/rules.md", Content: "be brief\n"}},
	}
	t.Cleanup(func() {
		if err := h.Remove(context.Background(), name); err != nil {
			t.Errorf("cleanup: %v; remove VM %s by hand", err, name)
		}
	})
	ctx := t.Context()

	vm, err := h.Up(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, tabs(t, vm), `
		shell  -
	`)
	assert.EqualText(t, run(t, vm, "cat ~/.herd-e2e/rules.md"), "be brief\n")
	assert.EqualText(t, run(t, vm, "pwd"), "/home/boxd/allele\n")

	// Up again changes nothing: still one session with one tab.
	vm, err = h.Up(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, tabs(t, vm), `
		shell  -
	`)

	// A probe stands in for an agent: it saves the task it got and
	// waits, as an agent would. The task holds what a shell would expand.
	probe := herd.Agent{Name: "probe", Cmd: []string{"sh", "-c", `printf %s "$1" > /tmp/herd-task; exec sleep 600`, "probe"}}
	task := `fix "item 4": it's $HOME, ` + "`id`" + `, -x`
	p, err := vm.Start(ctx, probe, task)
	if err != nil {
		t.Fatal(err)
	}
	if p.Label != "probe" || !strings.HasPrefix(p.Block, "block:") {
		t.Errorf("pane = %+v", p)
	}
	assert.EqualText(t, run(t, vm, "for i in $(seq 20); do [ -f /tmp/herd-task ] && break; sleep 1; done; cat /tmp/herd-task"), task)
	assert.Prints(t, tabs(t, vm), `
		shell  -
		probe  -
	`)
	assert.Prints(t, entry(t, h, name), `
		herd-e2e  running  ttl -
		  shell  -
		  probe  -
	`)

	// Start fast-forwards a clean main that fell behind origin...
	quiet := herd.Agent{Name: "quiet", Cmd: []string{"true"}}
	head := run(t, vm, "git rev-parse origin/main")
	run(t, vm, "git switch -q main && git reset -q --hard HEAD~1")
	if _, err := vm.Start(ctx, quiet, ""); err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, run(t, vm, "git rev-parse HEAD"), head)

	// ...and leaves a dirty one where it is.
	run(t, vm, "git reset -q --hard HEAD~1 && echo x >> README.md")
	behind := run(t, vm, "git rev-parse HEAD")
	if _, err := vm.Start(ctx, quiet, ""); err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, run(t, vm, "git rev-parse HEAD"), behind)

	if err := h.Remove(ctx, name); err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, name); err != nil {
		t.Fatalf("second Remove: %v", err)
	}
	f, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(f.Entries, func(e herd.Entry) bool { return e.Name == name }) || slices.Contains(f.Orphans, name+".boxd") {
		t.Errorf("%s still listed:\n%s", name, f)
	}
}

// A Rex host whose VM boxd deleted for its TTL shows in List as an
// orphan, and Remove takes it. No VM is made.
func TestOrphanHost(t *testing.T) {
	if os.Getenv("HERD_E2E") == "" {
		t.Skip("set HERD_E2E=1; see make herd-e2e")
	}
	name := fmt.Sprintf("herd-orphan-%d", time.Now().Unix()%1_000_000)
	h := &herd.Herd{}
	if out, err := exec.CommandContext(t.Context(), "rex", "hosts", "add", name+".boxd", "ssh://"+name+".boxd").CombinedOutput(); err != nil {
		t.Fatalf("rex hosts add: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = h.Remove(context.Background(), name) })

	f, err := h.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.Orphans, name+".boxd") {
		t.Fatalf("%s.boxd not an orphan:\n%s", name, f)
	}

	if err := h.Remove(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	f, err = h.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(f.Orphans, name+".boxd") {
		t.Errorf("%s.boxd still listed:\n%s", name, f)
	}
}

// entry lists the fleet and prints VM name's entry alone, under a fixed
// name and without its TTL, which ticks.
func entry(t *testing.T, h *herd.Herd, name string) fmt.Stringer {
	t.Helper()
	f, err := h.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(f.Entries, func(e herd.Entry) bool { return e.Name == name })
	if i < 0 {
		t.Fatalf("%s not listed:\n%s", name, f)
	}
	e := f.Entries[i]
	e.Name, e.TTL = "herd-e2e", "-"
	return herd.Fleet{Entries: []herd.Entry{e}}
}

func run(t *testing.T, vm *herd.VM, script string) string {
	t.Helper()
	out, err := vm.Run(t.Context(), script)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func tabs(t *testing.T, vm *herd.VM) herd.Panes {
	t.Helper()
	ps, err := vm.Panes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return ps
}
