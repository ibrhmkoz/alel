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

	if err := h.Up(ctx, name); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm(t, h, name), `
		herd-e2e  running
		  shell  -
	`)
	assert.EqualText(t, onVM(t, name, "cat .herd-e2e/rules.md"), "be brief\n")

	// Up again changes nothing: still one session with one tab.
	if err := h.Up(ctx, name); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm(t, h, name), `
		herd-e2e  running
		  shell  -
	`)

	// A probe stands in for an agent: it saves the task it got and
	// waits, as an agent would. The task holds what a shell would expand.
	probe := herd.Agent{Name: "probe", Cmd: []string{"sh", "-c", `printf %s "$1" > /tmp/herd-task; exec sleep 600`, "probe"}}
	task := `fix "item 4": it's $HOME, ` + "`id`" + `, -x`
	l, err := h.Run(ctx, name, probe, task)
	if err != nil {
		t.Fatal(err)
	}
	if l.Host != name+".boxd" || l.Session != name || l.Label != "probe" || !strings.HasPrefix(l.Block, "block:") {
		t.Errorf("launch = %v", l)
	}
	assert.EqualText(t, waitOnVM(t, name, "cat /tmp/herd-task"), task)
	assert.Prints(t, vm(t, h, name), `
		herd-e2e  running
		  shell  -
		  probe  -
	`)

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
	if slices.ContainsFunc(f.VMs, func(v herd.VM) bool { return v.Name == name }) || slices.Contains(f.Orphans, name+".boxd") {
		t.Errorf("%s still listed:\n%s", name, f)
	}
}

// vm lists the fleet and prints VM name alone, under a fixed name and
// without its TTL, which tick.
func vm(t *testing.T, h *herd.Herd, name string) fmt.Stringer {
	t.Helper()
	f, err := h.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(f.VMs, func(v herd.VM) bool { return v.Name == name })
	if i < 0 {
		t.Fatalf("%s not listed:\n%s", name, f)
	}
	v := f.VMs[i]
	var b strings.Builder
	fmt.Fprintf(&b, "herd-e2e  %s\n", v.Status)
	if v.Note != "" {
		fmt.Fprintf(&b, "  %s\n", v.Note)
	}
	for _, p := range v.Panes {
		fmt.Fprintf(&b, "  %s\n", strings.TrimSpace(p.Label+"  "+cmp(p.Status.State, "-")))
	}
	return stringer(b.String())
}

type stringer string

func (s stringer) String() string { return string(s) }

func cmp(s, empty string) string {
	if s == "" {
		return empty
	}
	return s
}

func onVM(t *testing.T, name, script string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "ssh", "-o", "BatchMode=yes", name+".boxd", script).Output()
	if err != nil {
		t.Fatalf("%s on %s: %v", script, name, err)
	}
	return string(out)
}

// waitOnVM runs script until it succeeds, for programs that start in
// the background.
func waitOnVM(t *testing.T, name, script string) string {
	t.Helper()
	for range 20 {
		out, err := exec.CommandContext(t.Context(), "ssh", "-o", "BatchMode=yes", name+".boxd", script).Output()
		if err == nil {
			return string(out)
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("%s on %s: no success in 20s", script, name)
	return ""
}
