package kovan

import (
	"fmt"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

// The logs below copy what Claude Code 2.1.339 wrote in a test on
// 2026-12-08, cut to the fields kovan reads.

func TestReplyToAMessageAnIdleAgentTook(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Run the tests."}
{"hook_event_name":"PostToolBatch","prompt_id":"a1"}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"All tests pass."}
`
	reply, ok := replyTo(log, 0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(reply, ok), "All tests pass. true")
}

func TestReplyToAMessageTakenAtTheNextToolBatch(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Run sleep 12, then echo step2. Then reply ALPHA."}
{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Also reply with the word BRAVO."}
{"hook_event_name":"PostToolBatch","prompt_id":"p1"}
{"hook_event_name":"PostToolBatch","prompt_id":"p1"}
{"hook_event_name":"Stop","prompt_id":"p1","last_assistant_message":"ALPHA\n\nBRAVO"}
`
	reply, ok := replyTo(log, 1, "Also reply with the word BRAVO.")
	assert.EqualText(t, fmt.Sprint(reply, ok), "ALPHA\n\nBRAVO true")
}

func TestReplyToAMessageThatWaitedForATurnOfItsOwn(t *testing.T) {
	// No tool batch came after ECHO. The turn p1 ended without it. The
	// queued message started turn q1, which has no UserPromptSubmit.
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Write a story. End with DELTA."}
{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Then reply with the single word ECHO."}
{"hook_event_name":"Stop","prompt_id":"p1","last_assistant_message":"...DELTA"}
`
	_, ok := replyTo(log, 1, "Then reply with the single word ECHO.")
	assert.EqualText(t, fmt.Sprint(ok), "false")

	log += `{"hook_event_name":"Stop","prompt_id":"q1","last_assistant_message":"ECHO"}
`
	reply, ok := replyTo(log, 1, "Then reply with the single word ECHO.")
	assert.EqualText(t, fmt.Sprint(reply, ok), "ECHO true")
}

func TestReplyWaitsForTheMessageToArrive(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"go on"}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"first answer"}
`
	// The same words sent before skip are an older message.
	_, ok := replyTo(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(ok), "false")

	log += `{"hook_event_name":"UserPromptSubmit","prompt_id":"b1","prompt":"go on"}
`
	_, ok = replyTo(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(ok), "false")

	log += `{"hook_event_name":"Stop","prompt_id":"b1","last_assistant_message":"second answer"}
`
	reply, ok := replyTo(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(reply, ok), "second answer true")
}

func TestReplyFindsAPasteThatClaudeWrapped(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"\n\n<pasted_content id=\"6ae8\">\nline one\nline two\n</pasted_content id=\"6ae8\">\n"}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"CHARLIE"}
`
	reply, ok := replyTo(log, 0, "line one\nline two\n")
	assert.EqualText(t, fmt.Sprint(reply, ok), "CHARLIE true")
}

func TestReplyToATurnThatFailed(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Fix the build."}
{"hook_event_name":"StopFailure","prompt_id":"a1"}
`
	reply, ok := replyTo(log, 0, "Fix the build.")
	assert.EqualText(t, fmt.Sprint(reply, ok), "(the turn failed) true")
}

func TestASubagentToolBatchDoesNotTakeTheMessage(t *testing.T) {
	// A subagent's tool batch is not a step of the main turn. The message
	// still waits for its own turn.
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Review the PR."}
{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Then merge it."}
{"hook_event_name":"PostToolBatch","prompt_id":"p1","agent_id":"sub1"}
{"hook_event_name":"Stop","prompt_id":"p1","last_assistant_message":"Looks good."}
{"hook_event_name":"Stop","prompt_id":"q1","last_assistant_message":"Merged."}
`
	reply, ok := replyTo(log, 1, "Then merge it.")
	assert.EqualText(t, fmt.Sprint(reply, ok), "Merged. true")
}

func TestATornLastLineIsNotReadYet(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Run the tests."}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_mess`
	_, ok := replyTo(log, 0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(ok), "false")
	assert.EqualText(t, fmt.Sprint(lines(log)), "1")

	log = `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Run the tests."}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"All tests pass."}
{"hook_event_name":"UserPromptSubmit","prompt_id":"b1","pro`
	reply, ok := replyTo(log, 0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(reply, ok), "All tests pass. true")
}

func TestClaudeHooksAppendEachEventToTheLog(t *testing.T) {
	assert.EqualText(t, claudeHooks(".kovan/turns/0a1b.ndjson"), `{"hooks":{`+
		`"PostToolBatch":[{"hooks":[{"type":"command","command":"mkdir -p \"$HOME/.kovan/turns\" && { tr -d '\\n'; echo; } >> \"$HOME/.kovan/turns/0a1b.ndjson\" || true"}]}],`+
		`"Stop":[{"hooks":[{"type":"command","command":"mkdir -p \"$HOME/.kovan/turns\" && { tr -d '\\n'; echo; } >> \"$HOME/.kovan/turns/0a1b.ndjson\" || true"}]}],`+
		`"StopFailure":[{"hooks":[{"type":"command","command":"mkdir -p \"$HOME/.kovan/turns\" && { tr -d '\\n'; echo; } >> \"$HOME/.kovan/turns/0a1b.ndjson\" || true"}]}],`+
		`"UserPromptSubmit":[{"hooks":[{"type":"command","command":"mkdir -p \"$HOME/.kovan/turns\" && { tr -d '\\n'; echo; } >> \"$HOME/.kovan/turns/0a1b.ndjson\" || true"}]}]}}`)
}
