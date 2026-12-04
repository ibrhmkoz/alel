package kovan_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/load"
	"github.com/ibrhmkoz/alel/pkg/ndjson"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// fakeAgent speaks Rex's Program Status Protocol as Claude Code and agy
// do, so the load costs no model tokens. It reports working, then done,
// for its task and for each line it reads.
var fakeAgent = []string{"sh", "-c", `
	report() { printf '\033]7501;state=%s:app=fake:msg=%s\033\\' "$1" "$(printf %s "$2" | base64 | tr -d '\n')"; }
	answer() { report working "$1"; sleep 1; report done "$1"; }
	answer "$1"
	while IFS= read -r line; do answer "$line"; done`, "fake", "start"}

// TestLoad runs kovan's commands from three workers at once against
// real VMs load-a and load-b, while a fourth worker injects faults. It
// writes the history to $KOVAN_LOAD_HISTORY (or a temp file) and checks
// it. It takes about ten minutes and both of boxd's machine slots, so
// it runs only with KOVAN_LOAD=1, as make load sets. KOVAN_LOAD_SEED
// draws the same calls again.
//
// To check a saved history again, without VMs, run TestCheckHistory with
// KOVAN_HISTORY=path.
func TestLoad(t *testing.T) {
	if os.Getenv("KOVAN_LOAD") == "" {
		t.Skip("set KOVAN_LOAD=1 to load real VMs; see make load")
	}
	ctx := t.Context()
	names := []string{"load-a", "load-b"}
	cfg := kovan.Config{Snapshot: "alel-base", TTL: "1h", Dir: "/home/boxd/alel"}
	for _, name := range names {
		if err := kovan.Remove(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, name := range names {
			if err := kovan.Remove(context.Background(), name); err != nil {
				t.Errorf("cleanup: %v; remove VM %s by hand", err, name)
			}
		}
	})

	seed := uint64(time.Now().UnixNano())
	if s := os.Getenv("KOVAN_LOAD_SEED"); s != "" {
		var err error
		if seed, err = strconv.ParseUint(s, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	path := os.Getenv("KOVAN_LOAD_HISTORY")
	if path == "" {
		path = filepath.Join(os.TempDir(), fmt.Sprintf("kovan-load-%d.ndjson", seed))
	}
	t.Logf("seed %d, history %s", seed, path)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	history := load.NewHistory(file)

	name := func(r *rand.Rand) string { return names[r.IntN(len(names))] }
	// Each call gets five minutes. A call that hangs fails, and the load
	// goes on.
	timed := func(run func(ctx context.Context) (any, error)) func(ctx context.Context) (any, error) {
		return func(ctx context.Context) (any, error) {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
			defer cancel()
			return run(ctx)
		}
	}
	ls := load.Call{Command: "ls", Run: timed(func(ctx context.Context) (any, error) { return kovan.List(ctx) })}
	commands := []load.Command{
		{Weight: 2, Draw: func(r *rand.Rand) load.Call {
			name := name(r)
			return load.Call{Command: "up", Args: []string{name}, Run: timed(func(ctx context.Context) (any, error) {
				_, err := kovan.Up(ctx, name, cfg)
				return nil, err
			})}
		}},
		{Weight: 4, Draw: func(r *rand.Rand) load.Call {
			name, agent := name(r), []string{"claude", "agy"}[r.IntN(2)]
			return load.Call{Command: "run", Args: []string{name, agent}, Run: timed(func(ctx context.Context) (any, error) {
				vm, err := kovan.Up(ctx, name, cfg)
				if err != nil {
					return nil, err
				}
				tab, err := vm.Start(ctx, agent, fakeAgent...)
				if err != nil {
					return nil, err
				}
				return tab.Label(), nil
			})}
		}},
		{Weight: 3, Draw: func(*rand.Rand) load.Call { return ls }},
		{Weight: 1, Draw: func(r *rand.Rand) load.Call {
			name := name(r)
			return load.Call{Command: "rm", Args: []string{name}, Run: timed(func(ctx context.Context) (any, error) {
				return nil, kovan.Remove(ctx, name)
			})}
		}},
	}
	// A fault comes at a random time in the round. The wait is in Draw,
	// so the history doesn't count it.
	fault := func(command string, run func(ctx context.Context, name string) error) load.Command {
		return load.Command{Weight: 1, Draw: func(r *rand.Rand) load.Call {
			time.Sleep(time.Duration(r.IntN(30)) * time.Second)
			name := name(r)
			return load.Call{Command: command, Args: []string{name}, Run: timed(func(ctx context.Context) (any, error) {
				return nil, run(ctx, name)
			})}
		}}
	}
	faults := []load.Command{
		fault("stop", func(ctx context.Context, name string) error {
			if out, err := exec.CommandContext(ctx, "boxd", "machine", "stop", name).CombinedOutput(); err != nil {
				return fmt.Errorf("boxd machine stop: %w: %s", err, out)
			}
			return nil
		}),
		fault("drop-host", func(ctx context.Context, name string) error {
			return rex.RemoveHost(ctx, name+".kovan")
		}),
		fault("kill-session", func(ctx context.Context, name string) error {
			sessions, err := rex.Remote(name+".kovan").Sessions(ctx, rex.SessionFilter{Label: name})
			if err != nil {
				return err
			}
			for _, s := range sessions {
				if err := s.Kill(ctx); err != nil {
					return err
				}
			}
			return nil
		}),
	}

	const rounds = 3
	for round := range rounds {
		var g errgroup.Group
		g.Go(func() error {
			return load.Workers{History: history, Count: 3, Calls: 4, Process: 0, Seed: seed + uint64(round), Commands: commands}.Run(ctx)
		})
		g.Go(func() error {
			return load.Workers{History: history, Count: 1, Calls: 1, Process: 3, Seed: seed + uint64(round), Commands: faults}.Run(ctx)
		})
		if err := g.Wait(); err != nil {
			t.Fatal(err)
		}
		// Two ls with nothing beside them must agree.
		_, _ = history.Do(ctx, 4, ls)
		_, _ = history.Do(ctx, 4, ls)
	}
	// At rest: one more ls heals what it can, then read what is left.
	out, err := history.Do(ctx, 4, ls)
	if err != nil {
		t.Fatal(err)
	}
	fleet := out.(kovan.Fleet)
	_, err = history.Do(ctx, 4, load.Call{Command: "final", Run: timed(func(ctx context.Context) (any, error) {
		return rest(ctx, fleet, names)
	})})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Err(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	checkFile(t, path, names)
}

// rest reads the Rex hosts of names, and the sessions of each that
// fleet lists as running.
func rest(ctx context.Context, fleet kovan.Fleet, names []string) (restState, error) {
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		return restState{}, err
	}
	state := restState{Hosts: []string{}, Sessions: map[string]int{}}
	for _, host := range hosts {
		if slices.ContainsFunc(names, func(name string) bool { return host == name+".kovan" }) {
			state.Hosts = append(state.Hosts, host)
		}
	}
	for _, vm := range fleet.VMs {
		if !slices.Contains(names, vm.Name) || vm.Status != "running" {
			continue
		}
		sessions, err := rex.Remote(vm.Name+".kovan").Sessions(ctx, rex.SessionFilter{Label: vm.Name})
		if err != nil {
			return restState{}, err
		}
		state.Sessions[vm.Name] = len(sessions)
	}
	return state, nil
}

// TestCheckHistory checks a saved history again: KOVAN_HISTORY=path.
func TestCheckHistory(t *testing.T) {
	path := os.Getenv("KOVAN_HISTORY")
	if path == "" {
		t.Skip("set KOVAN_HISTORY to a history TestLoad wrote")
	}
	checkFile(t, path, []string{"load-a", "load-b"})
}

func checkFile(t *testing.T, path string, names []string) {
	t.Helper()
	records, err := ndjson.ReadFile[load.Record](path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d calls:\n%s", len(records), load.Summarize(records))
	if !slices.ContainsFunc(records, func(r load.Record) bool { return r.Command == "final" }) {
		t.Error("history has no final record: the load did not finish")
	}
	found, err := problems(records, names, filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range found {
		t.Error(p)
	}
	if len(found) > 0 {
		t.Logf("a VM that is not linearizable is drawn in %s/NAME.html", filepath.Dir(path))
	}
}
