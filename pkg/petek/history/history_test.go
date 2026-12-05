package history_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/load"
	"github.com/ibrhmkoz/alel/pkg/ndjson"
	"github.com/ibrhmkoz/alel/pkg/petek/history"
)

// These tests feed the history checks small hand-written histories, to
// show what each check accepts and what it flags. Times are in ns.

func check(t *testing.T, text string) string {
	t.Helper()
	records, err := ndjson.Decode[load.Record](strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	found, err := history.Problems(records, []string{"a"}, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(found, "\n")
}

func TestCleanHistoryPasses(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"run","args":["a","claude"],"start_ns":20,"end_ns":30,"output":"claude"}
{"process":1,"command":"run","args":["a","claude"],"start_ns":40,"end_ns":50,"output":"claude-2"}
{"process":0,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"},{"label":"claude-2"}]}]}}
{"process":0,"command":"rm","args":["a"],"start_ns":80,"end_ns":90}
{"process":0,"command":"ls","start_ns":100,"end_ns":110,"output":{"vms":[]}}
{"process":0,"command":"final","start_ns":120,"end_ns":130,"output":{"hosts":[],"sessions":{"b":1}}}
`), "")
}

// ls may see a VM halfway through up: made, but with no session yet.
func TestLsMaySeeUpHalfway(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":100}
{"process":1,"command":"ls","start_ns":10,"end_ns":20,"output":{"vms":[{"name":"a","status":"running"}]}}
{"process":1,"command":"ls","start_ns":110,"end_ns":120,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "")
}

// A failed run may still have left its tab.
func TestFailedRunMayLeaveATab(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"run","args":["a","agy"],"start_ns":20,"end_ns":30,"error":"ssh: broken pipe"}
{"process":1,"command":"stop","args":["a"],"start_ns":25,"end_ns":26,"error":"boxd: busy"}
{"process":0,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"agy"}]}]}}
`), "")
}

// Two runs at once that both get label claude: neither ran first.
func TestTwoRunsWithOneLabelFail(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"run","args":["a","claude"],"start_ns":20,"end_ns":40,"output":"claude"}
{"process":1,"command":"run","args":["a","claude"],"start_ns":25,"end_ns":45,"output":"claude"}
{"process":0,"command":"ls","start_ns":50,"end_ns":60,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"},{"label":"claude"}]}]}}
`), `
ls at 50ns: a has 2 tabs labeled claude
a: not linearizable
`[1:])
}

func TestLsAfterRmMustNotListTheVM(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"rm","args":["a"],"start_ns":20,"end_ns":30}
{"process":0,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), `
rm a returned at 30ns, but ls at 40ns lists it
a: not linearizable
`[1:])
	// An up beside them may make it again.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"rm","args":["a"],"start_ns":20,"end_ns":30}
{"process":1,"command":"up","args":["a"],"start_ns":25,"end_ns":35}
{"process":0,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "")
}

func TestLsAfterRunMustShowItsTab(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","agy"],"start_ns":0,"end_ns":10,"output":"agy"}
{"process":0,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), `
run a returned agy at 10ns, but ls at 20ns shows running [shell]
a: not linearizable
`[1:])
}

// Faults drop tabs: stop and kill-session. After them, up makes a new
// session with only a shell.
func TestFaultsDropTabs(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":9,"command":"kill-session","args":["a"],"start_ns":20,"end_ns":30}
{"process":0,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running"}]}}
{"process":9,"command":"stop","args":["a"],"start_ns":60,"end_ns":70}
{"process":0,"command":"ls","start_ns":80,"end_ns":90,"output":{"vms":[{"name":"a","status":"stopped"}]}}
{"process":0,"command":"up","args":["a"],"start_ns":100,"end_ns":110}
{"process":0,"command":"ls","start_ns":120,"end_ns":130,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "")
}

func TestTabsOnlyGrow(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
{"process":1,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"claude"}]}]}}
`), `
a lost shell between ls at 20ns and ls at 40ns
quiet ls at 20ns, ls at 40ns: a is running [claude], want running [claude,shell]
a: not linearizable
`[1:])
}

func TestErrorsNeedACause(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10,"error":"git: index.lock exists"}
{"process":0,"command":"rm","args":["a"],"start_ns":20,"end_ns":30,"error":"boxd: busy"}
{"process":1,"command":"ls","start_ns":40,"end_ns":50,"error":"rex: timeout"}
`), `
up a at 0s failed with no fault beside it: git: index.lock exists
rm a at 20ns failed with no fault beside it: boxd: busy
ls at 40ns failed with no fault beside it: rex: timeout
`[1:])
	// A fault on another VM excuses ls, but not a call on this VM.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10,"error":"ssh: closed"}
{"process":1,"command":"ls","start_ns":0,"end_ns":10,"error":"ssh: closed"}
{"process":9,"command":"stop","args":["b"],"start_ns":5,"end_ns":6}
`), `
up a at 0s failed with no fault beside it: ssh: closed
`[1:])
}

func TestAtRest(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":0,"command":"final","start_ns":40,"end_ns":50,"output":{"hosts":["a.petek","b.petek"],"sessions":{"a":2}}}
`), `
at rest, Rex hosts are ["a.petek" "b.petek"], want ["a.petek"]
at rest, a has 2 sessions
`[1:])
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"final","start_ns":40,"end_ns":50,"output":{"hosts":[],"sessions":{}}}
`), "final record does not follow an ls")
}

// Quiet stretches: two ls with calls one after another between them,
// and nothing beside. Each call's effect follows from the first ls.
func TestQuietStepsFollow(t *testing.T) {
	// Every rule holds: run adds the next free label, drop-host heals
	// unseen, up after kill-session gives a shell, rm and stop.
	assert.EqualText(t, check(t, `
{"process":4,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":4,"command":"run","args":["a","claude"],"start_ns":40,"end_ns":50,"output":"claude"}
{"process":4,"command":"drop-host","args":["a"],"start_ns":60,"end_ns":70}
{"process":4,"command":"run","args":["a","claude"],"start_ns":80,"end_ns":90,"output":"claude-2"}
{"process":4,"command":"ls","start_ns":100,"end_ns":110,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"claude-2"},{"label":"shell"},{"label":"claude"}]}]}}
{"process":4,"command":"kill-session","args":["a"],"start_ns":120,"end_ns":130}
{"process":4,"command":"up","args":["a"],"start_ns":140,"end_ns":150}
{"process":4,"command":"ls","start_ns":160,"end_ns":170,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":4,"command":"stop","args":["a"],"start_ns":180,"end_ns":190}
{"process":4,"command":"ls","start_ns":200,"end_ns":210,"output":{"vms":[{"name":"a","status":"stopped"}]}}
{"process":4,"command":"run","args":["a","agy"],"start_ns":220,"end_ns":230,"output":"agy"}
{"process":4,"command":"ls","start_ns":240,"end_ns":250,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"agy"}]}]}}
{"process":4,"command":"rm","args":["a"],"start_ns":260,"end_ns":270}
{"process":4,"command":"ls","start_ns":280,"end_ns":290,"output":{"vms":[]}}
`), "")
}

func TestQuietStepsCatchADrift(t *testing.T) {
	// A host dropped before up must not cost the tabs.
	assert.EqualText(t, check(t, `
{"process":4,"command":"ls","start_ns":0,"end_ns":10,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"agy"}]}]}}
{"process":4,"command":"drop-host","args":["a"],"start_ns":20,"end_ns":30}
{"process":4,"command":"up","args":["a"],"start_ns":40,"end_ns":50}
{"process":4,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":4,"command":"up","args":["a"],"start_ns":80,"end_ns":90}
`), `
a lost agy between ls at 0s and ls at 60ns
quiet ls at 0s, drop-host a, up a, ls at 60ns: a is running [shell], want running [agy,shell]
a: not linearizable
`[1:])
	// A run must take the next free label.
	assert.EqualText(t, check(t, `
{"process":4,"command":"ls","start_ns":0,"end_ns":10,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"agy"}]}]}}
{"process":4,"command":"run","args":["a","agy"],"start_ns":20,"end_ns":30,"output":"agy"}
{"process":4,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"agy"},{"label":"agy"}]}]}}
`), `
ls at 40ns: a has 2 tabs labeled agy
quiet ls at 0s, run a agy, ls at 40ns: run a agy gave agy, want agy-2
a: not linearizable
`[1:])
	// Other VMs stay as they were.
	records, err := ndjson.Decode[load.Record](strings.NewReader(`
{"process":4,"command":"up","args":["a"],"start_ns":0,"end_ns":1}
{"process":4,"command":"up","args":["b"],"start_ns":2,"end_ns":3}
{"process":4,"command":"stop","args":["b"],"start_ns":4,"end_ns":5}
{"process":4,"command":"ls","start_ns":10,"end_ns":20,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]},{"name":"b","status":"stopped"}]}}
{"process":4,"command":"rm","args":["a"],"start_ns":30,"end_ns":40}
{"process":4,"command":"ls","start_ns":50,"end_ns":60,"output":{"vms":[]}}
`))
	if err != nil {
		t.Fatal(err)
	}
	found, err := history.Problems(records, []string{"a", "b"}, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, strings.Join(found, "\n"), `
quiet ls at 10ns, rm a, ls at 50ns: b is absent, want stopped []
b: not linearizable
`[1:])
}

// The model rejects what petek can't do, even when no ls shows it.
func TestModelRejectsTheImpossible(t *testing.T) {
	// A run must return the next free label.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"run","args":["a","claude"],"start_ns":20,"end_ns":30,"output":"claude-5"}
`), "a: not linearizable")
	// A stop can't work on a VM that was never made.
	assert.EqualText(t, check(t, `
{"process":9,"command":"stop","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"stopped"}]}}
`), "a: not linearizable")
	// kill-session can't work on a stopped VM: Rex there is down.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":9,"command":"stop","args":["a"],"start_ns":20,"end_ns":30}
{"process":9,"command":"kill-session","args":["a"],"start_ns":40,"end_ns":50}
`), "a: not linearizable")
	// ls can't show a VM no one made, even one still starting.
	assert.EqualText(t, check(t, `
{"process":0,"command":"ls","start_ns":0,"end_ns":10,"output":{"vms":[{"name":"a","status":"pending"}]}}
`), "a: not linearizable")
	// ls can't show a stopped VM as running.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":9,"command":"stop","args":["a"],"start_ns":20,"end_ns":30}
{"process":0,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running"}]}}
`), "a: not linearizable")
}

// A failed call may have done nothing at all.
func TestFailedRunMayDoNothing(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"run","args":["a","agy"],"start_ns":20,"end_ns":30,"error":"ssh: broken pipe"}
{"process":9,"command":"drop-host","args":["a"],"start_ns":25,"end_ns":26}
{"process":0,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "")
}

// A note means ls could not read the tabs. Then any tabs fit.
func TestANoteHidesTheTabs(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":1,"command":"ls","start_ns":20,"end_ns":40,"output":{"vms":[{"name":"a","status":"running","note":"unreachable: ssh timed out"}]}}
{"process":9,"command":"drop-host","args":["a"],"start_ns":25,"end_ns":30}
`), "")
}

func TestQuietNeedsNothingBeside(t *testing.T) {
	// An rm that starts while the second ls runs makes the stretch not
	// quiet. So the up's effect is not checked.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":4,"command":"up","args":["a"],"start_ns":40,"end_ns":50}
{"process":4,"command":"ls","start_ns":60,"end_ns":80,"output":{"vms":[]}}
{"process":1,"command":"rm","args":["a"],"start_ns":65,"end_ns":70}
`), "")
	// A failed second ls ends no stretch.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":4,"command":"ls","start_ns":40,"end_ns":50,"error":"rex: timeout"}
`), "ls at 40ns failed with no fault beside it: rex: timeout")
}

func TestAtRestNeedsNoNoteAndOneSession(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","note":"unreachable: ssh timed out"}]}}
{"process":0,"command":"final","start_ns":40,"end_ns":50,"output":{"hosts":["a.petek"],"sessions":{"a":1,"b":1}}}
`), "at rest, ls notes a: unreachable: ssh timed out")
}

func TestDrawsAVMThatIsNotLinearizable(t *testing.T) {
	records, err := ndjson.Decode[load.Record](strings.NewReader(`
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":1,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
`))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := history.Problems(records, []string{"a"}, history.Options{Draw: dir}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"create"`, `"session"`, `start claude -\u003e claude`, "running [shell,claude]"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("a.html lacks %q", want)
		}
	}
	if _, err := history.Problems(records, []string{"a"}, history.Options{Draw: filepath.Join(dir, "missing")}); err == nil {
		t.Error("Problems drew into a missing folder")
	}
}

// A history too tangled to check in time is reported, not passed.
func TestLinearizabilityTimeout(t *testing.T) {
	var b strings.Builder
	for i := range 40 {
		fmt.Fprintf(&b, `{"process":%d,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":100,"error":"ssh: closed"}`+"\n", i)
		fmt.Fprintf(&b, `{"process":%d,"command":"ls","start_ns":0,"end_ns":100,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"},{"label":"claude-%d"}]}]}}`+"\n", 100+i, i+2)
	}
	records, err := ndjson.Decode[load.Record](strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	found, err := history.Problems(records, []string{"a"}, history.Options{Timeout: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(found, "a: linearizability unknown after 1ms") {
		t.Errorf("problems %q lack the timeout", found)
	}
}

// petek.List returns an empty Fleet with its error. So a failed ls has
// an output too. The checks must not read it.
func TestFailedLsIsNotRead(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":null},"error":"boxd: timeout"}
{"process":4,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "ls at 20ns failed with no fault beside it: boxd: timeout")
	// A failed rm is not final.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"rm","args":["a"],"start_ns":20,"end_ns":30,"error":"boxd: busy"}
{"process":9,"command":"drop-host","args":["a"],"start_ns":25,"end_ns":26}
{"process":0,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "")
}

// Calls that ran at the same time are not a quiet stretch, even with
// ls on both ends. Here up ran before rm, though rm started first.
func TestQuietNeedsOneCallAtATime(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":4,"command":"ls","start_ns":0,"end_ns":10,"output":{"vms":[]}}
{"process":1,"command":"rm","args":["a"],"start_ns":20,"end_ns":50}
{"process":2,"command":"up","args":["a"],"start_ns":30,"end_ns":40}
{"process":4,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[]}}
`), "")
}

// A VM the first ls saw starting is not checked: what a call does to it
// is not known.
func TestQuietSkipsAnUnsettledVM(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"starting"}]}}
{"process":4,"command":"drop-host","args":["a"],"start_ns":40,"end_ns":50}
{"process":4,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "")
	// But a note on the second ls is a drift.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":4,"command":"up","args":["a"],"start_ns":40,"end_ns":50}
{"process":4,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"running","note":"unreachable: ssh timed out"}]}}
`), "quiet ls at 20ns, up a, ls at 60ns: a is running (unreachable: ssh timed out), want running [shell]")
}

// An ls that saw the VM in a passing state read no tabs. So it can't
// miss one.
func TestPassingStateReadsNoTabs(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":1,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"pending"}]}}
{"process":9,"command":"drop-host","args":["a"],"start_ns":25,"end_ns":26}
`), "")
}

// Times of a second or more print rounded to 0.1s.
func TestLongTimesPrintRounded(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":12345678901,"end_ns":12345678902,"error":"git: index.lock exists"}
`), "up a at 12.3s failed with no fault beside it: git: index.lock exists")
}

func TestCoverage(t *testing.T) {
	records, err := ndjson.Decode[load.Record](strings.NewReader(`
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":100}
{"process":1,"command":"run","args":["a","claude"],"start_ns":50,"end_ns":150,"output":"claude"}
{"process":2,"command":"rm","args":["b"],"start_ns":60,"end_ns":70}
{"process":3,"command":"stop","args":["a"],"start_ns":140,"end_ns":145}
{"process":3,"command":"drop-host","args":["a"],"start_ns":160,"end_ns":170}
{"process":3,"command":"kill-session","args":["b"],"start_ns":160,"end_ns":170}
{"process":4,"command":"ls","start_ns":200,"end_ns":210,"output":{"vms":[]}}
{"process":4,"command":"up","args":["a"],"start_ns":220,"end_ns":230}
{"process":4,"command":"drop-host","args":["a"],"start_ns":240,"end_ns":250}
{"process":4,"command":"ls","start_ns":260,"end_ns":270,"output":{"vms":[]}}
{"process":0,"command":"final","start_ns":300,"end_ns":310,"output":{"hosts":[],"sessions":{}}}
`))
	if err != nil {
		t.Fatal(err)
	}
	// up and run on a overlap. rm is on b. stop lands beside run; the
	// two faults at 160 land beside nothing, and on each other.
	assert.Prints(t, history.Covers(records), "1 concurrent pairs, 1 faults beside a call, 2 quiet calls, 0 cut, 0 answers")
}

// Calls of one run happen in order: create, session, start. So a run
// that worked beside an rm can't have made its tab before the rm and
// its VM after.
func TestRunPartsKeepTheirOrder(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"run","args":["a","claude"],"start_ns":20,"end_ns":60,"output":"claude"}
{"process":9,"command":"rm","args":["a"],"start_ns":30,"end_ns":40}
{"process":0,"command":"ls","start_ns":70,"end_ns":80,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "a: not linearizable")
}

// ssh does not wake a stopped VM. So a run that a stop cut short leaves
// no tab to show up after the next up.
func TestNoTabsWhileStopped(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"run","args":["a","claude"],"start_ns":20,"end_ns":60,"error":"ssh: closed"}
{"process":9,"command":"stop","args":["a"],"start_ns":30,"end_ns":40}
{"process":0,"command":"ls","start_ns":70,"end_ns":80,"output":{"vms":[{"name":"a","status":"stopped"}]}}
{"process":0,"command":"up","args":["a"],"start_ns":90,"end_ns":100}
{"process":0,"command":"ls","start_ns":110,"end_ns":120,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
`), `
quiet ls at 70ns, up a, ls at 110ns: a is running [claude,shell], want running [shell]
a: not linearizable
`)
}

func TestAtRestHostsInAnyOrder(t *testing.T) {
	records, err := ndjson.Decode[load.Record](strings.NewReader(`
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":1,"command":"up","args":["b"],"start_ns":0,"end_ns":10}
{"process":0,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]},{"name":"b","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":0,"command":"final","start_ns":40,"end_ns":50,"output":{"hosts":["b.petek","a.petek"],"sessions":{"a":1,"b":1}}}
`))
	if err != nil {
		t.Fatal(err)
	}
	found, err := history.Problems(records, []string{"b", "a"}, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, strings.Join(found, "\n"), "")
}

// A run whose session was killed midway can't start its tab.
func TestStartNeedsTheSession(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"run","args":["a","claude"],"start_ns":20,"end_ns":60,"output":"claude"}
{"process":9,"command":"kill-session","args":["a"],"start_ns":30,"end_ns":40}
{"process":0,"command":"ls","start_ns":70,"end_ns":80,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"claude"}]}]}}
`), "a: not linearizable")
}

// A VM on standby keeps its tabs. ls can't read them till a call wakes
// the VM.
func TestPausedVMKeepsItsTabs(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
{"process":4,"command":"pause","args":["a"],"start_ns":40,"end_ns":50}
{"process":4,"command":"drop-host","args":["a"],"start_ns":55,"end_ns":56}
{"process":4,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"standby"}]}}
{"process":4,"command":"run","args":["a","claude"],"start_ns":80,"end_ns":90,"output":"claude-2"}
{"process":4,"command":"ls","start_ns":100,"end_ns":110,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"},{"label":"claude-2"}]}]}}
`), "")
	// Waking it with its tabs gone is a drift.
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
{"process":4,"command":"hibernate","args":["a"],"start_ns":40,"end_ns":50}
{"process":4,"command":"up","args":["a"],"start_ns":80,"end_ns":90}
{"process":4,"command":"ls","start_ns":100,"end_ns":110,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), `
run a returned claude at 10ns, but ls at 100ns shows running [shell]
a lost claude between ls at 20ns and ls at 100ns
quiet ls at 20ns, hibernate a, up a, ls at 100ns: a is running [shell], want running [claude,shell]
a: not linearizable
`)
	// pause can't work on a VM no one made.
	assert.EqualText(t, check(t, `
{"process":9,"command":"pause","args":["a"],"start_ns":0,"end_ns":10}
`), "a: not linearizable")
	// A stopped VM stays stopped.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"stop","args":["a"],"start_ns":20,"end_ns":30}
{"process":4,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"stopped"}]}}
{"process":4,"command":"pause","args":["a"],"start_ns":60,"end_ns":70}
{"process":4,"command":"ls","start_ns":80,"end_ns":90,"output":{"vms":[{"name":"a","status":"stopped"}]}}
`), "")
}

// A call cut short on purpose needs no fault beside it.
func TestCutCallsNeedNoCause(t *testing.T) {
	records, err := ndjson.Decode[load.Record](strings.NewReader(`
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10,"error":"cut after 3s: context deadline exceeded"}
{"process":0,"command":"run","args":["a","claude"],"start_ns":20,"end_ns":30,"error":"rex: context deadline exceeded"}
`))
	if err != nil {
		t.Fatal(err)
	}
	found, err := history.Problems(records, []string{"a"}, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, strings.Join(found, "\n"), "run a claude at 20ns failed with no fault beside it: rex: context deadline exceeded")
	assert.Prints(t, history.Covers(records), "0 concurrent pairs, 0 faults beside a call, 0 quiet calls, 1 cut, 0 answers")
}

// Only a call wakes a VM on standby. ls does not.
func TestLsDoesNotWakeAPausedVM(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"pause","args":["a"],"start_ns":20,"end_ns":30}
{"process":4,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"standby"}]}}
{"process":4,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), "a: not linearizable")
	// kill-session wakes it: Rex is reached over ssh.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"pause","args":["a"],"start_ns":20,"end_ns":30}
{"process":4,"command":"kill-session","args":["a"],"start_ns":40,"end_ns":50}
{"process":4,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"running"}]}}
`), "")
	// A stopped VM can't be on standby.
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":4,"command":"stop","args":["a"],"start_ns":20,"end_ns":30}
{"process":4,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"standby"}]}}
`), "a: not linearizable")
}

// send and wait talk to a program. In the load it is a fake that reports
// done with the last line it read. Send returns at once and prints
// nothing. A wait after it shows the text.
func TestWaitAfterSendShowsTheAnswer(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":40,"end_ns":50,"output":{"label":"claude","status":{"state":"done","msg":"note 7"}}}
{"process":1,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
`), "")
	// An old answer and a wait that returns mid-turn are each wrong.
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":40,"end_ns":50,"output":{"label":"claude","status":{"state":"done","msg":"start"}}}
{"process":0,"command":"send","args":["a","claude","note 8"],"start_ns":60,"end_ns":70}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":80,"end_ns":90,"output":{"label":"claude","status":{"state":"working","msg":"note 8"}}}
`), `
wait a claude at 40ns saw "start", want "note 7", the answer to a send at 20ns
wait a claude at 80ns returned while working
`[1:])
	// A wait sees the answer to a send made since the last wait. An
	// older answer is wrong.
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":0,"command":"send","args":["a","claude","note 8"],"start_ns":40,"end_ns":50}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":60,"end_ns":70,"output":{"label":"claude","status":{"state":"done","msg":"start"}}}
`), `wait a claude at 60ns saw "start", want "note 7" or "note 8", the answer to a send at 20ns, 40ns`)
}

// Rex's status has no turn id. So with send 7 then send 8, a wait may
// end at the answer to either.
func TestWaitAfterTwoSendsMaySeeEither(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":0,"command":"send","args":["a","claude","note 8"],"start_ns":40,"end_ns":50}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":60,"end_ns":70,"output":{"label":"claude","status":{"state":"done","msg":"note 7"}}}
`), "")
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":0,"command":"send","args":["a","claude","note 8"],"start_ns":40,"end_ns":50}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":60,"end_ns":70,"output":{"label":"claude","status":{"state":"done","msg":"note 8"}}}
`), "")
}

// The sends of an earlier round are not candidates: a wait that saw their
// answer once must not see it again.
func TestWaitDoesNotSeeAnOlderRound(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":40,"end_ns":50,"output":{"label":"claude","status":{"state":"done","msg":"note 7"}}}
{"process":0,"command":"send","args":["a","claude","note 8"],"start_ns":60,"end_ns":70}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":80,"end_ns":90,"output":{"label":"claude","status":{"state":"done","msg":"note 7"}}}
`), `wait a claude at 80ns saw "note 7", want "note 8", the answer to a send at 60ns`)
	// A failed wait does not end a round.
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":4,"command":"drop-host","args":["a"],"start_ns":35,"end_ns":55}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":40,"end_ns":50,"error":"host a.petek could not be reached"}
{"process":0,"command":"send","args":["a","claude","note 8"],"start_ns":60,"end_ns":70}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":80,"end_ns":90,"output":{"label":"claude","status":{"state":"done","msg":"note 7"}}}
`), "")
}

// A new program under the label has no answer to the old send. So a
// wait after something dropped the tabs is not checked.
func TestWaitAfterTabsWereDroppedIsNotChecked(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":4,"command":"kill-session","args":["a"],"start_ns":35,"end_ns":38}
{"process":0,"command":"run","args":["a","claude"],"start_ns":40,"end_ns":45,"output":"claude"}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":50,"end_ns":60,"output":{"label":"claude","status":{"state":"done","msg":"start"}}}
`), "")
}

// A wait that failed has no report to check.
func TestFailedWaitIsNotChecked(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":4,"command":"drop-host","args":["a"],"start_ns":35,"end_ns":60}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":40,"end_ns":50,"error":"host a.petek could not be reached"}
`), "")
}

// A send says nothing about its report, so a lone send is not checked.
// Even an odd output does not count as a problem.
func TestSendReportsNothing(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30,"output":{"label":"claude","status":{"state":"done","msg":"start"}}}
`), "")
}

// Two sends on one tab at once may take each other's answer. So a wait
// after both is not checked.
func TestSendsAtOnceAreNotChecked(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":40}
{"process":1,"command":"send","args":["a","claude","note 8"],"start_ns":25,"end_ns":35}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":50,"end_ns":60,"output":{"label":"claude","status":{"state":"done","msg":"note 7"}}}
`), "")
}

// "no tab" is an answer, not a failure: it needs no fault beside it.
// But it must be true.
func TestNoTabMustBeTrue(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","agy","hi"],"start_ns":20,"end_ns":30,"error":"no tab: a has no tab \"agy\""}
{"process":0,"command":"wait","args":["b","claude"],"start_ns":40,"end_ns":50,"error":"no tab: VM b is gone"}
`), "")
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":20,"end_ns":30,"error":"no tab: a has no tab \"claude\""}
`), "a: not linearizable")
	// Nor can a send or wait work on a tab that is not there.
	assert.EqualText(t, check(t, `
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"wait","args":["a","agy"],"start_ns":20,"end_ns":30,"output":{"label":"agy","status":{"state":"done","msg":"start"}}}
`), "a: not linearizable")
}

// send and wait reach the VM over ssh. So they wake one on standby.
func TestSendWakesAPausedVM(t *testing.T) {
	assert.EqualText(t, check(t, `
{"process":4,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
{"process":4,"command":"pause","args":["a"],"start_ns":40,"end_ns":50}
{"process":4,"command":"wait","args":["a","claude"],"start_ns":60,"end_ns":70,"output":{"label":"claude","status":{"state":"done","msg":"start"}}}
{"process":4,"command":"ls","start_ns":80,"end_ns":90,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
`), "")
	// A wait on a running VM leaves it and its tabs as they are.
	assert.EqualText(t, check(t, `
{"process":4,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":4,"command":"ls","start_ns":20,"end_ns":30,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
{"process":4,"command":"wait","args":["a","claude"],"start_ns":40,"end_ns":50,"output":{"label":"claude","status":{"state":"done","msg":"start"}}}
{"process":4,"command":"ls","start_ns":60,"end_ns":70,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"},{"label":"claude"}]}]}}
`), "")
	// A quiet wait on a tab ls did not show worked by mistake.
	assert.EqualText(t, check(t, `
{"process":4,"command":"ls","start_ns":0,"end_ns":10,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
{"process":4,"command":"wait","args":["a","claude"],"start_ns":20,"end_ns":30,"output":{"label":"claude","status":{"state":"done","msg":"start"}}}
{"process":4,"command":"ls","start_ns":40,"end_ns":50,"output":{"vms":[{"name":"a","status":"running","tabs":[{"label":"shell"}]}]}}
`), `
quiet ls at 0s, wait a claude, ls at 40ns: wait a claude worked, but a has no tab claude
a: not linearizable
`[1:])
}

// A load whose sends all ran beside each other checked no answer. The
// load test fails on that. Only waits count.
func TestAnswersCount(t *testing.T) {
	records, err := ndjson.Decode[load.Record](strings.NewReader(`
{"process":0,"command":"run","args":["a","claude"],"start_ns":0,"end_ns":10,"output":"claude"}
{"process":0,"command":"send","args":["a","claude","note 7"],"start_ns":20,"end_ns":30}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":40,"end_ns":50,"output":{"label":"claude","status":{"state":"done","msg":"note 7"}}}
{"process":0,"command":"send","args":["a","claude","note 8"],"start_ns":60,"end_ns":80}
{"process":1,"command":"send","args":["a","claude","note 9"],"start_ns":65,"end_ns":75}
{"process":0,"command":"wait","args":["a","claude"],"start_ns":90,"end_ns":95,"output":{"label":"claude","status":{"state":"done","msg":"note 8"}}}
`))
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, history.Covers(records), "0 concurrent pairs, 0 faults beside a call, 0 quiet calls, 0 cut, 1 answers")
}
