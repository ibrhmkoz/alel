package kovan_test

import (
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/load"
	"github.com/ibrhmkoz/alel/pkg/ndjson"
)

// These tests feed the history checks small hand-written histories, to
// show what each check accepts and what it flags. Times are in ns.

func check(t *testing.T, history string) string {
	t.Helper()
	records, err := ndjson.Decode[load.Record](strings.NewReader(history))
	if err != nil {
		t.Fatal(err)
	}
	found, err := problems(records, []string{"a"}, "")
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
{"process":0,"command":"final","start_ns":120,"end_ns":130,"output":{"hosts":[],"sessions":{}}}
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
quiet ls at 20ns and 40ns disagree on a: running [shell,claude], then running [claude]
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
{"process":0,"command":"final","start_ns":40,"end_ns":50,"output":{"hosts":["a.kovan","b.kovan"],"sessions":{"a":2}}}
`), `
at rest, Rex hosts are ["a.kovan" "b.kovan"], want ["a.kovan"]
at rest, a has 2 sessions
`[1:])
	assert.EqualText(t, check(t, `
{"process":0,"command":"up","args":["a"],"start_ns":0,"end_ns":10}
{"process":0,"command":"final","start_ns":40,"end_ns":50,"output":{"hosts":[],"sessions":{}}}
`), "final record does not follow an ls")
}
