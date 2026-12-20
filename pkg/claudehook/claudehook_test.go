package claudehook_test

import (
	"fmt"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/claudehook"
)

// The logs below follow what Claude Code 2.1.339 wrote on a VM on
// 2026-12-08, cut to the fields Reply reads.

func ExampleAgent_Reply() {
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Write a story. End with DELTA."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then reply with only the word ECHO."}
{"hook_event_name":"Stop","last_assistant_message":"...DELTA"}
{"hook_event_name":"Stop","last_assistant_message":"ECHO"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 1, "Then reply with only the word ECHO.")
	fmt.Println(progress, reply)
	// Output: ended ECHO
}

func TestReplyToAMessageAnIdleAgentTook(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Run the tests."}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"Stop","last_assistant_message":"All tests pass."}
{"hook_event_name":"UserPromptSubmit","prompt":"Say hi."}
{"hook_event_name":"Stop","last_assistant_message":"hi"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 3, "Say hi.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended hi")
}

func TestReplyToAMessageTakenAtTheNextToolBatch(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Run sleep 12, then echo step2. Then reply ALPHA."}
{"hook_event_name":"UserPromptSubmit","prompt":"Also reply with the word BRAVO."}
`
	reply, progress := claudehook.Agent{}.Reply(log, 1, "Also reply with the word BRAVO.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "running ")

	log += `{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"Stop","last_assistant_message":"ALPHA\n\nBRAVO"}
`
	reply, progress = claudehook.Agent{}.Reply(log, 1, "Also reply with the word BRAVO.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended ALPHA\n\nBRAVO")
}

func TestReplyToAMessageThatWaitedForATurnOfItsOwn(t *testing.T) {
	// No tool batch came after ECHO. The story turn ended without it.
	// ECHO then started a turn that has no UserPromptSubmit.
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Write a story. End with DELTA."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then reply with only the word ECHO."}
{"hook_event_name":"Stop","last_assistant_message":"...DELTA"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 1, "Then reply with only the word ECHO.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "queued ...DELTA")

	log += `{"hook_event_name":"Stop","last_assistant_message":"ECHO"}
`
	reply, progress = claudehook.Agent{}.Reply(log, 1, "Then reply with only the word ECHO.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended ECHO")
}

func TestMessagesThatWaitShareTheNextTurn(t *testing.T) {
	// GOLF and ECHO waited out the story turn. They went into the next
	// turn together. HOTEL came while that turn ran. It had no event yet.
	// HOTEL waited for a turn of its own.
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Write a 3000-word story. End with DELTA."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then write a 2000-word story. End with GOLF."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then reply with only the word ECHO."}
{"hook_event_name":"Stop","last_assistant_message":"...DELTA."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then reply with only the word HOTEL."}
{"hook_event_name":"Stop","last_assistant_message":"...GOLF\n\nECHO"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 2, "Then reply with only the word ECHO.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended ...GOLF\n\nECHO")
	reply, progress = claudehook.Agent{}.Reply(log, 4, "Then reply with only the word HOTEL.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "queued ...GOLF\n\nECHO")

	log += `{"hook_event_name":"Stop","last_assistant_message":"HOTEL"}
`
	reply, progress = claudehook.Agent{}.Reply(log, 4, "Then reply with only the word HOTEL.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), "ended HOTEL false")
}

func TestATaskNotificationIsAMessageToo(t *testing.T) {
	// A background shell ended. Claude Code started a turn for it, with
	// its own UserPromptSubmit. KILO came while that turn ran.
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Run sleep 45 in the background. Reply STARTED."}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"Stop","last_assistant_message":"STARTED"}
{"hook_event_name":"UserPromptSubmit","prompt":"<task-notification>\n<task-id>bm53givj1</task-id>\n</task-notification>"}
{"hook_event_name":"UserPromptSubmit","prompt":"Reply with only the word KILO."}
{"hook_event_name":"Stop","last_assistant_message":"The background command finished."}
{"hook_event_name":"Stop","last_assistant_message":"KILO"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 4, "Reply with only the word KILO.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended KILO")
}

func TestReplyWaitsForTheMessageToArrive(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"go on"}
{"hook_event_name":"Stop","last_assistant_message":"first answer"}
`
	// The same words sent before skip are an older message.
	_, progress := claudehook.Agent{}.Reply(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	// A prompt that only contains the words is someone else's.
	log += `{"hook_event_name":"UserPromptSubmit","prompt":"go on, but run lint first"}
`
	_, progress = claudehook.Agent{}.Reply(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	log += `{"hook_event_name":"UserPromptSubmit","prompt":"go"}
`
	_, progress = claudehook.Agent{}.Reply(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	// The first prompt that holds the message is the one. The same words
	// again are a later message.
	log += `{"hook_event_name":"UserPromptSubmit","prompt":" go on\n"}
{"hook_event_name":"UserPromptSubmit","prompt":"go on"}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"Stop","last_assistant_message":"second answer"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended second answer")
}

func TestReplyFindsAPasteThatClaudeWrapped(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"\n\n<pasted_content id=\"6ae8\">\nline one\nline two\n</pasted_content id=\"6ae8\">\n"}
{"hook_event_name":"Stop","last_assistant_message":"CHARLIE"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 0, "line one\nline two\n")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended CHARLIE")

	_, progress = claudehook.Agent{}.Reply(log, 0, "line one")
	assert.EqualText(t, fmt.Sprint(progress), "ended")
	_, progress = claudehook.Agent{}.Reply(log, 0, "line three")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
}

func TestReplyToATurnThatFailed(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Fix the build."}
{"hook_event_name":"StopFailure","last_assistant_message":"API Error: Rate limit reached"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 0, "Fix the build.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), "ended API Error: Rate limit reached true")

	log = `{"hook_event_name":"UserPromptSubmit","prompt":"Fix the build."}
{"hook_event_name":"StopFailure"}
`
	reply, progress = claudehook.Agent{}.Reply(log, 0, "Fix the build.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended (the turn failed)")
}

func TestASubagentToolBatchDoesNotTakeTheMessage(t *testing.T) {
	// A subagent's tool batch is not a step of the main turn. The message
	// still waits for its own turn.
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Review the PR."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then merge it."}
{"hook_event_name":"PostToolBatch","agent_id":"sub1"}
{"hook_event_name":"Stop","last_assistant_message":"Looks good."}
{"hook_event_name":"Stop","last_assistant_message":"Merged."}
`
	reply, progress := claudehook.Agent{}.Reply(log, 1, "Then merge it.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended Merged.")
}

func TestATurnCutByEscHealsAtTheNextToolBatch(t *testing.T) {
	// Esc cut the first turn. It has no Stop. The log still looks busy.
	// LIMA started a new turn. Its Stop only gives a guess.
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Refactor the parser."}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"UserPromptSubmit","prompt":"Reply with only the word LIMA."}
{"hook_event_name":"Stop","last_assistant_message":"LIMA"}
`
	reply, progress := claudehook.Agent{}.Reply(log, 2, "Reply with only the word LIMA.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "queued LIMA")

	// A turn with a tool batch ends the confusion.
	log += `{"hook_event_name":"UserPromptSubmit","prompt":"Run the tests."}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"Stop","last_assistant_message":"All tests pass."}
{"hook_event_name":"UserPromptSubmit","prompt":"Reply with only the word MIKE."}
{"hook_event_name":"Stop","last_assistant_message":"MIKE"}
`
	reply, progress = claudehook.Agent{}.Reply(log, 7, "Reply with only the word MIKE.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended MIKE")
}

func TestATornLastLineIsNotReadYet(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt":"Run the tests."}
{"hook_event_name":"Stop","last_assistant_mess`
	_, progress := claudehook.Agent{}.Reply(log, 0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(progress), "running")

	log = `{"hook_event_name":"UserPromptSubmit","prompt":"Run the tests."}
{"hook_event_name":"Stop","last_assistant_message":"All tests pass."}
{"hook_event_name":"UserPromptSubmit","prompt":"Run the tests."}
{"hook_event_name":"Stop","last_assistant_message":"oops"}
not json
{"hook_event_name":"UserPromptSubmit","pro`
	reply, progress := claudehook.Agent{}.Reply(log, 0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended All tests pass.")
	// The line that does not parse keeps its place. skip counts it.
	reply, progress = claudehook.Agent{}.Reply(log, 2, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended oops")
	_, progress = claudehook.Agent{}.Reply(log, 4, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
}

func TestCommandRunsClaudeUnattended(t *testing.T) {
	claude := claudehook.Agent{}
	assert.EqualText(t, fmt.Sprintf("%q", claude.Command("-fix item 4", "")), `["claude" "--permission-mode" "bypassPermissions" "--" "-fix item 4"]`)
	assert.EqualText(t, fmt.Sprintf("%q", claude.Command("", "")), `["claude" "--permission-mode" "bypassPermissions"]`)
	argv := claude.Command("fix item 4", ".kovan/turns/A1.ndjson")
	assert.EqualText(t, fmt.Sprintf("%q", argv[:4]), `["claude" "--permission-mode" "bypassPermissions" "--settings"]`)
	assert.EqualText(t, argv[4], claudehook.Settings(".kovan/turns/A1.ndjson"))
	assert.EqualText(t, fmt.Sprintf("%q", argv[5:]), `["--" "fix item 4"]`)
	assert.EqualText(t, fmt.Sprint(claude.Files() == nil), "true")
}

func TestSettingsAppendEachEventToTheLog(t *testing.T) {
	command := `L=\"$HOME/.kovan/turns/A1.ndjson\" && mkdir -p \"$(dirname \"$L\")\" && ` +
		`jq -c '{hook_event_name, prompt_id, agent_id, prompt, last_assistant_message}' | ` +
		`flock \"$L.lock\" sh -c 'cat >> \"$1\"' sh \"$L\" || true`
	hook := `[{"hooks":[{"type":"command","command":"` + command + `"}]}]`
	assert.EqualText(t, claudehook.Settings(".kovan/turns/A1.ndjson"),
		`{"hooks":{"PostToolBatch":`+hook+`,"Stop":`+hook+`,"StopFailure":`+hook+`,"UserPromptSubmit":`+hook+`}}`)
}

func TestTurnsAroundTheMessageDoNotChangeItsReply(t *testing.T) {
	queue := `{"hook_event_name":"UserPromptSubmit","prompt":"Write a story. End with DELTA."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then write a story. End with GOLF."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then reply ECHO."}
{"hook_event_name":"Stop","last_assistant_message":"...DELTA."}
{"hook_event_name":"UserPromptSubmit","prompt":"Then reply HOTEL."}
{"hook_event_name":"Stop","last_assistant_message":"...GOLF ECHO"}
{"hook_event_name":"Stop","last_assistant_message":"HOTEL"}
`
	batch := `{"hook_event_name":"UserPromptSubmit","prompt":"Run the tests."}
{"hook_event_name":"UserPromptSubmit","prompt":"Also run lint."}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"StopFailure","last_assistant_message":"API Error: Overloaded"}
`
	earlier := `{"hook_event_name":"UserPromptSubmit","prompt":"Earlier work."}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"Stop","last_assistant_message":"done before"}
`
	later := `{"hook_event_name":"UserPromptSubmit","prompt":"Later work."}
{"hook_event_name":"Stop","last_assistant_message":"done after"}
`
	cases := []struct {
		log     string
		skip    int
		message string
	}{
		{queue, 1, "Then write a story. End with GOLF."},
		{queue, 2, "Then reply ECHO."},
		{queue, 4, "Then reply HOTEL."},
		{batch, 1, "Also run lint."},
		{batch, 0, "Run the tests."},
	}
	for _, c := range cases {
		reply, progress := claudehook.Agent{}.Reply(c.log, c.skip, c.message)
		want := fmt.Sprint(progress, " ", reply)
		reply, progress = claudehook.Agent{}.Reply(earlier+c.log, c.skip+3, c.message)
		assert.EqualText(t, fmt.Sprint(progress, " ", reply), want)
		reply, progress = claudehook.Agent{}.Reply(c.log+later, c.skip, c.message)
		assert.EqualText(t, fmt.Sprint(progress, " ", reply), want)
	}
}
