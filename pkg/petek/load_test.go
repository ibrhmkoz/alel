package petek_test

import (
	"context"
	"errors"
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

	"github.com/ibrhmkoz/alel/pkg/load"
	"github.com/ibrhmkoz/alel/pkg/ndjson"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/petek/history"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// fakeProgram speaks Rex's Program Status Protocol as Claude Code and agy
// do, so the load costs no model tokens. It reports working, then done,
// for its task and for each line it reads.
var fakeProgram = []string{"sh", "-c", `
	report() { printf '\033]7501;state=%s:app=fake:msg=%s\033\\' "$1" "$(printf %s "$2" | base64 | tr -d '\n')"; }
	answer() { report working "$1"; sleep 1; report done "$1"; }
	answer "$1"
	while IFS= read -r line; do answer "$line"; done`, "fake", "start"}

// TestLoad runs petek's commands from three workers at once against
// real VMs load-a and load-b, while a fourth worker injects faults. It
// writes the history to $PETEK_LOAD_HISTORY (or a temp file) and checks
// it. It takes about ten minutes and both of boxd's machine slots, so
// it runs only with PETEK_LOAD=1, as make load sets. PETEK_LOAD_SEED
// draws the same calls again.
//
// To check a saved history again, without VMs, run TestCheckHistory with
// PETEK_HISTORY=path.
func TestLoad(t *testing.T) {
	if os.Getenv("PETEK_LOAD") == "" {
		t.Skip("set PETEK_LOAD=1 to load real VMs; see make load")
	}
	ctx := t.Context()
	names := []string{"load-a", "load-b"}
	cfg := petek.Config{Snapshot: "alel-base", TTL: "1h", Dir: "/home/boxd/alel"}
	for _, name := range names {
		if err := petek.Remove(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, name := range names {
			if err := petek.Remove(context.Background(), name); err != nil {
				t.Errorf("cleanup: %v; remove VM %s by hand", err, name)
			}
		}
	})

	seed := uint64(time.Now().UnixNano())
	if s := os.Getenv("PETEK_LOAD_SEED"); s != "" {
		var err error
		if seed, err = strconv.ParseUint(s, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	path := os.Getenv("PETEK_LOAD_HISTORY")
	if path == "" {
		path = filepath.Join(os.TempDir(), fmt.Sprintf("petek-load-%d.ndjson", seed))
	}
	t.Logf("seed %d, history %s", seed, path)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	record := load.NewHistory(file)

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
	ls := load.Call{Command: "ls", Run: timed(func(ctx context.Context) (any, error) { return petek.List(ctx) })}
	commands := []load.Command{
		{Weight: 2, Draw: func(r *rand.Rand) load.Call {
			name := name(r)
			return load.Call{Command: "up", Args: []string{name}, Run: timed(func(ctx context.Context) (any, error) {
				_, err := petek.Up(ctx, name, cfg)
				return nil, err
			})}
		}},
		{Weight: 4, Draw: func(r *rand.Rand) load.Call {
			name, program := name(r), []string{"echo", "cat"}[r.IntN(2)]
			return load.Call{Command: "run", Args: []string{name, program}, Run: timed(func(ctx context.Context) (any, error) {
				vm, err := petek.Up(ctx, name, cfg)
				if err != nil {
					return nil, err
				}
				tab, err := vm.Start(ctx, program, fakeProgram...)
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
				return nil, petek.Remove(ctx, name)
			})}
		}},
		// A cut call is an up or run cut short, as when petek is killed
		// or the user presses Ctrl-C. Then ssh, rex and boxd die with it.
		{Weight: 2, Draw: func(r *rand.Rand) load.Call {
			name, after := name(r), time.Duration(1+r.IntN(10))*time.Second
			call := load.Call{Command: "up", Args: []string{name}, Run: func(ctx context.Context) (any, error) {
				_, err := petek.Up(ctx, name, cfg)
				return nil, err
			}}
			if r.IntN(2) == 0 {
				call = load.Call{Command: "run", Args: []string{name, "echo"}, Run: func(ctx context.Context) (any, error) {
					vm, err := petek.Up(ctx, name, cfg)
					if err != nil {
						return nil, err
					}
					tab, err := vm.Start(ctx, "echo", fakeProgram...)
					if err != nil {
						return nil, err
					}
					return tab.Label(), nil
				}}
			}
			run := call.Run
			call.Run = func(parent context.Context) (any, error) {
				ctx, cancel := context.WithTimeout(parent, after)
				defer cancel()
				out, err := run(ctx)
				if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) && parent.Err() == nil {
					return out, fmt.Errorf("cut after %v: %w", after, err)
				}
				return out, err
			}
			return call
		}},
		// send and wait to a tab a run may have made. A missing tab is
		// an answer the model checks.
		{Weight: 2, Draw: func(r *rand.Rand) load.Call {
			name, label := name(r), []string{"echo", "cat", "echo-2"}[r.IntN(3)]
			text := fmt.Sprintf("note %d: it's $HOME", r.IntN(1_000_000))
			return load.Call{Command: "send", Args: []string{name, label, text}, Run: timed(func(ctx context.Context) (any, error) {
				tab, err := petek.FindTab(ctx, name, label)
				if err != nil {
					return nil, err
				}
				return nil, tab.Send(ctx, text)
			})}
		}},
		{Weight: 2, Draw: func(r *rand.Rand) load.Call {
			name, label := name(r), []string{"echo", "cat", "echo-2"}[r.IntN(3)]
			return load.Call{Command: "wait", Args: []string{name, label}, Run: timed(func(ctx context.Context) (any, error) {
				tab, err := petek.FindTab(ctx, name, label)
				if err != nil {
					return nil, err
				}
				return tab.Wait(ctx)
			})}
		}},
	}
	// In a round, a fault comes at a random time. The wait is in Draw,
	// so the history doesn't count it. The quiet phase doesn't wait.
	fault := func(command string, wait bool, run func(ctx context.Context, name string) error) load.Command {
		return load.Command{Weight: 1, Draw: func(r *rand.Rand) load.Call {
			if wait {
				time.Sleep(time.Duration(r.IntN(30)) * time.Second)
			}
			name := name(r)
			return load.Call{Command: command, Args: []string{name}, Run: timed(func(ctx context.Context) (any, error) {
				return nil, run(ctx, name)
			})}
		}}
	}
	stop := func(ctx context.Context, name string) error {
		if out, err := exec.CommandContext(ctx, "boxd", "machine", "stop", name).CombinedOutput(); err != nil {
			return fmt.Errorf("boxd machine stop: %w: %s", err, out)
		}
		return nil
	}
	dropHost := func(ctx context.Context, name string) error {
		return rex.RemoveHost(ctx, name+".petek")
	}
	killSession := func(ctx context.Context, name string) error {
		sessions, err := rex.Remote(name+".petek").Sessions(ctx, rex.SessionFilter{Label: name})
		if err != nil {
			return err
		}
		for _, s := range sessions {
			if err := s.Kill(ctx); err != nil {
				return err
			}
		}
		return nil
	}
	sleep := func(how string) func(ctx context.Context, name string) error {
		return func(ctx context.Context, name string) error {
			if out, err := exec.CommandContext(ctx, "boxd", "machine", how, name).CombinedOutput(); err != nil {
				return fmt.Errorf("boxd machine %s: %w: %s", how, err, out)
			}
			return nil
		}
	}
	faults := []load.Command{
		fault("stop", true, stop), fault("drop-host", true, dropHost), fault("kill-session", true, killSession),
		fault("pause", true, sleep("pause")), fault("hibernate", true, sleep("hibernate")),
	}
	// The quiet phase draws petek's commands but ls and cut calls, and
	// faults that don't wait.
	quiet := append(slices.Clone(commands[:2]), commands[3], commands[5], commands[6],
		fault("stop", false, stop), fault("drop-host", false, dropHost), fault("kill-session", false, killSession),
		fault("pause", false, sleep("pause")), fault("hibernate", false, sleep("hibernate")))

	const rounds = 3
	for round := range rounds {
		var g errgroup.Group
		g.Go(func() error {
			return load.Workers{History: record, Count: 3, Calls: 4, Process: 0, Seed: seed + uint64(round), Commands: commands}.Run(ctx)
		})
		g.Go(func() error {
			return load.Workers{History: record, Count: 1, Calls: 2, Process: 3, Seed: seed + uint64(round), Commands: faults}.Run(ctx)
		})
		if err := g.Wait(); err != nil {
			t.Fatal(err)
		}
		// The quiet phase: calls one at a time, with ls between, so each
		// call's effect shows. Sometimes two calls run between two ls.
		r := rand.New(rand.NewPCG(seed+uint64(round), 99))
		_, _ = record.Do(ctx, 4, ls)
		_, _ = record.Do(ctx, 4, ls)
		for k := range 4 {
			c := pick(r, quiet)
			_, _ = record.Do(ctx, 4, c.Draw(r))
			if k == 3 || r.IntN(2) == 0 {
				_, _ = record.Do(ctx, 4, ls)
			}
		}
		// Random labels mostly miss. So each round also talks to a tab
		// it just made, and the answer check has something to check: run,
		// wait, send, wait.
		vm := name(r)
		out, err := record.Do(ctx, 4, load.Call{Command: "run", Args: []string{vm, "echo"}, Run: timed(func(ctx context.Context) (any, error) {
			v, err := petek.Up(ctx, vm, cfg)
			if err != nil {
				return nil, err
			}
			tab, err := v.Start(ctx, "echo", fakeProgram...)
			if err != nil {
				return nil, err
			}
			return tab.Label(), nil
		})})
		if err == nil {
			label, text := out.(string), fmt.Sprintf("note %d: it's $HOME", r.IntN(1_000_000))
			// Start returns at the fake's first report, working. A message
			// sent now queues behind it, and the wait may see that turn's
			// answer. So wait for the tab first.
			_, _ = record.Do(ctx, 4, load.Call{Command: "wait", Args: []string{vm, label}, Run: timed(func(ctx context.Context) (any, error) {
				tab, err := petek.FindTab(ctx, vm, label)
				if err != nil {
					return nil, err
				}
				return tab.Wait(ctx)
			})})
			_, _ = record.Do(ctx, 4, load.Call{Command: "send", Args: []string{vm, label, text}, Run: timed(func(ctx context.Context) (any, error) {
				tab, err := petek.FindTab(ctx, vm, label)
				if err != nil {
					return nil, err
				}
				return nil, tab.Send(ctx, text)
			})})
			_, _ = record.Do(ctx, 4, load.Call{Command: "wait", Args: []string{vm, label}, Run: timed(func(ctx context.Context) (any, error) {
				tab, err := petek.FindTab(ctx, vm, label)
				if err != nil {
					return nil, err
				}
				return tab.Wait(ctx)
			})})
			_, _ = record.Do(ctx, 4, ls)
		}
	}
	// At rest: one more ls heals what it can, then read what is left.
	out, err := record.Do(ctx, 4, ls)
	if err != nil {
		t.Fatal(err)
	}
	fleet := out.(petek.Fleet)
	_, err = record.Do(ctx, 4, load.Call{Command: "final", Run: timed(func(ctx context.Context) (any, error) {
		return rest(ctx, fleet, names)
	})})
	if err != nil {
		t.Fatal(err)
	}
	if err := record.Err(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	checkFile(t, path, names)
}

// rest reads the Rex hosts of names, and the sessions of each that
// fleet lists as running.
func rest(ctx context.Context, fleet petek.Fleet, names []string) (history.RestState, error) {
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		return history.RestState{}, err
	}
	state := history.RestState{Hosts: []string{}, Sessions: map[string]int{}}
	for _, host := range hosts {
		if slices.ContainsFunc(names, func(name string) bool { return host == name+".petek" }) {
			state.Hosts = append(state.Hosts, host)
		}
	}
	for _, vm := range fleet.VMs {
		if !slices.Contains(names, vm.Name) || vm.Status != "running" {
			continue
		}
		sessions, err := rex.Remote(vm.Name+".petek").Sessions(ctx, rex.SessionFilter{Label: vm.Name})
		if err != nil {
			return history.RestState{}, err
		}
		state.Sessions[vm.Name] = len(sessions)
	}
	return state, nil
}

// TestCheckHistory checks a saved history again: PETEK_HISTORY=path.
func TestCheckHistory(t *testing.T) {
	path := os.Getenv("PETEK_HISTORY")
	if path == "" {
		t.Skip("set PETEK_HISTORY to a history TestLoad wrote")
	}
	checkFile(t, path, []string{"load-a", "load-b"})
}

func checkFile(t *testing.T, path string, names []string) {
	t.Helper()
	records, err := ndjson.ReadFile[load.Record](path)
	if err != nil {
		t.Fatal(err)
	}
	// Workers run closed loop, so these times hide waits under load.
	// They show what is slow, not how slow petek gets.
	t.Logf("%d calls, closed loop:\n%s", len(records), load.Summarize(records))
	// Checks that pass on a load that tested nothing say nothing.
	coverage := history.Covers(records)
	t.Logf("tested: %s", coverage)
	if coverage.Concurrent == 0 || coverage.FaultsBeside == 0 || coverage.QuietCalls == 0 || coverage.Cut == 0 || coverage.Answers == 0 {
		t.Error("the load left a check with nothing to check")
	}
	if !slices.ContainsFunc(records, func(r load.Record) bool { return r.Command == "final" }) {
		t.Error("history has no final record: the load did not finish")
	}
	found, err := history.Problems(records, names, history.Options{Draw: filepath.Dir(path), Timeout: time.Minute})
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

// pick draws a command by weight, as load's workers do.
func pick(r *rand.Rand, commands []load.Command) load.Command {
	total := 0
	for _, c := range commands {
		total += c.Weight
	}
	n := r.IntN(total)
	for _, c := range commands {
		if n < c.Weight {
			return c
		}
		n -= c.Weight
	}
	panic("unreachable")
}
