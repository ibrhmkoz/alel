package herd_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// TestOnARealVM runs herd against real boxd, Rex and ssh: herd only
// composes those commands, so a fake of them would test the fake. It
// makes VM herd-e2e from allele-base (about a minute, one of the org's
// machine slots, a cent of credit), so it runs only with HERD_E2E=1:
//
//	make herd-e2e
func TestOnARealVM(t *testing.T) {
	if os.Getenv("HERD_E2E") == "" {
		t.Skip("set HERD_E2E=1 to make a boxd VM; see make herd-e2e")
	}
	ctx := t.Context()
	h := &herd.Herd{
		Snapshot: "allele-base", TTL: "1h", Dir: "/home/boxd/allele",
		Files: []herd.File{{Path: ".herd-e2e/rules.md", Content: "be brief\n"}},
	}
	// A run that died halfway leaves herd-e2e behind; start clean.
	if err := h.Remove(ctx, "herd-e2e"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Remove(context.Background(), "herd-e2e"); err != nil {
			t.Errorf("cleanup: %v; remove VM herd-e2e by hand", err)
		}
	})

	vm, err := h.Up(ctx, "herd-e2e")
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm, `
		herd-e2e  running
		  shell  -
	`)
	out, err := vm.Run(ctx, "cat ~/.herd-e2e/rules.md && pwd")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "be brief\n/home/boxd/allele\n")

	vm, err = h.Up(ctx, "herd-e2e")
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm, `
		herd-e2e  running
		  shell  -
	`)

	// A probe stands in for an agent: it saves the task it got and
	// waits, as an agent would. The task holds what a shell would expand.
	probe := herd.Agent{Name: "probe", Cmd: []string{"sh", "-c", `printf %s "$1" > /tmp/herd-task; exec sleep 600`, "probe"}}
	task := `fix "item 4": it's $HOME, ` + "`id`" + `, -x`
	if err := vm.Start(ctx, probe, task); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm, `
		herd-e2e  running
		  shell  -
		  probe  -
	`)
	out, err = vm.Run(ctx, "for i in $(seq 20); do [ -f /tmp/herd-task ] && break; sleep 1; done; cat /tmp/herd-task")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, task)

	f, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), vm.String()) {
		t.Errorf("List lacks\n%s\nin\n%s", vm, f)
	}

	// Start fast-forwards a clean main that fell behind origin, and
	// leaves a dirty one where it is.
	quiet := herd.Agent{Name: "quiet", Cmd: []string{"true"}}
	out, err = vm.Run(ctx, "git switch -q main && git reset -q --hard origin/main~1 && git rev-parse origin/main")
	if err != nil {
		t.Fatal(err)
	}
	if err := vm.Start(ctx, quiet, ""); err != nil {
		t.Fatal(err)
	}
	head, err := vm.Run(ctx, "git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, head, out)

	out, err = vm.Run(ctx, "git reset -q --hard origin/main~1 && echo x >> README.md && git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if err := vm.Start(ctx, quiet, ""); err != nil {
		t.Fatal(err)
	}
	head, err = vm.Run(ctx, "git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, head, out)

	if err := h.Remove(ctx, "herd-e2e"); err != nil {
		t.Fatal(err)
	}
	f, err = h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.String(), "herd-e2e") {
		t.Errorf("herd-e2e still listed:\n%s", f)
	}
}

// A Rex host whose VM boxd deleted for its TTL shows in List as an
// orphan, and Remove takes it. No VM is made.
func TestOrphanHost(t *testing.T) {
	if os.Getenv("HERD_E2E") == "" {
		t.Skip("set HERD_E2E=1; see make herd-e2e")
	}
	ctx := t.Context()
	h := &herd.Herd{}
	if out, err := exec.CommandContext(ctx, "rex", "hosts", "add", "herd-orphan.boxd", "ssh://herd-orphan.boxd").CombinedOutput(); err != nil {
		t.Fatalf("rex hosts add: %v: %s", err, out)
	}
	t.Cleanup(func() {
		if err := h.Remove(context.Background(), "herd-orphan"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	f, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), "herd-orphan.boxd: Rex host without a VM; herd rm herd-orphan\n") {
		t.Fatalf("no orphan line in\n%s", f)
	}

	if err := h.Remove(ctx, "herd-orphan"); err != nil {
		t.Fatal(err)
	}
	f, err = h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.String(), "herd-orphan") {
		t.Errorf("herd-orphan still listed:\n%s", f)
	}
}
