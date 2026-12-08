package kovan_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// The logs below copy what Claude Code 2.1.339 wrote in a test on
// 2026-12-08, cut to the fields kovan keeps.

func TestReplyToAMessageAnIdleAgentTook(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Run the tests."}
{"hook_event_name":"PostToolBatch","prompt_id":"a1"}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"All tests pass."}
`
	reply, step := kovan.Log(log).Reply(0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(step, reply), "ended All tests pass.")
}

func TestReplyToAMessageTakenAtTheNextToolBatch(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Run sleep 12, then echo step2. Then reply ALPHA."}
{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Also reply with the word BRAVO."}
{"hook_event_name":"PostToolBatch","prompt_id":"p1"}
{"hook_event_name":"PostToolBatch","prompt_id":"p1"}
{"hook_event_name":"Stop","prompt_id":"p1","last_assistant_message":"ALPHA\n\nBRAVO"}
`
	reply, step := kovan.Log(log).Reply(1, "Also reply with the word BRAVO.")
	assert.EqualText(t, fmt.Sprint(step, reply), "ended ALPHA\n\nBRAVO")
}

func TestReplyToAMessageThatWaitedForATurnOfItsOwn(t *testing.T) {
	// No tool batch came after ECHO. The turn p1 ended without it. The
	// queued message started turn q1, which has no UserPromptSubmit.
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Write a story. End with DELTA."}
{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Then reply with the single word ECHO."}
`
	reply, step := kovan.Log(log).Reply(1, "Then reply with the single word ECHO.")
	assert.EqualText(t, fmt.Sprint(step, reply), "running ")

	log += `{"hook_event_name":"Stop","prompt_id":"p1","last_assistant_message":"...DELTA"}
`
	reply, step = kovan.Log(log).Reply(1, "Then reply with the single word ECHO.")
	assert.EqualText(t, fmt.Sprint(step, reply), "queued ...DELTA")

	log += `{"hook_event_name":"Stop","prompt_id":"q1","last_assistant_message":"ECHO"}
`
	reply, step = kovan.Log(log).Reply(1, "Then reply with the single word ECHO.")
	assert.EqualText(t, fmt.Sprint(step, reply), "ended ECHO")
}

func TestReplyWaitsForTheMessageToArrive(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"go on"}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"first answer"}
`
	// The same words sent before skip are an older message.
	_, step := kovan.Log(log).Reply(2, "go on")
	assert.EqualText(t, fmt.Sprint(step), "unseen")

	// A prompt that only contains the words is someone else's.
	log += `{"hook_event_name":"UserPromptSubmit","prompt_id":"b1","prompt":"go on, but run lint first"}
`
	_, step = kovan.Log(log).Reply(2, "go on")
	assert.EqualText(t, fmt.Sprint(step), "unseen")

	log += `{"hook_event_name":"UserPromptSubmit","prompt_id":"b1","prompt":"go on"}
{"hook_event_name":"Stop","prompt_id":"b1","last_assistant_message":"second answer"}
`
	reply, step := kovan.Log(log).Reply(2, "go on")
	assert.EqualText(t, fmt.Sprint(step, reply), "queued second answer")
}

func TestReplyFindsAPasteThatClaudeWrapped(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"\n\n<pasted_content id=\"6ae8\">\nline one\nline two\n</pasted_content id=\"6ae8\">\n"}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"CHARLIE"}
`
	reply, step := kovan.Log(log).Reply(0, "line one\nline two\n")
	assert.EqualText(t, fmt.Sprint(step, reply), "ended CHARLIE")
}

func TestReplyToATurnThatFailed(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Fix the build."}
{"hook_event_name":"StopFailure","prompt_id":"a1"}
`
	reply, step := kovan.Log(log).Reply(0, "Fix the build.")
	assert.EqualText(t, fmt.Sprint(step, reply), "ended (the turn failed)")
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
	reply, step := kovan.Log(log).Reply(1, "Then merge it.")
	assert.EqualText(t, fmt.Sprint(step, reply), "ended Merged.")
}

func TestATornLastLineIsNotReadYet(t *testing.T) {
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Run the tests."}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_mess`
	_, step := kovan.Log(log).Reply(0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(step), "running")
	assert.EqualText(t, fmt.Sprint(kovan.Log(log).Lines()), "1")

	log = `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Run the tests."}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"All tests pass."}
{"hook_event_name":"UserPromptSubmit","prompt_id":"b1","pro`
	reply, step := kovan.Log(log).Reply(0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(step, reply), "ended All tests pass.")
}

func TestJudgeEndsOnTheReply(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	record := kovan.Sent{ID: "A1", Skip: 0, Message: "Run the tests.", Before: sent}
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Run the tests."}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"All tests pass."}
`
	// A background shell keeps the status working after the turn ends.
	answer, outcome := record.Check("claude", kovan.Log(log), rex.Status{State: "working", Msg: "1 shell still running", UpdatedAt: sent})
	assert.EqualText(t, fmt.Sprint(answer, " | ", outcome), "claude [done]\nAll tests pass. | done")
}

func TestJudgeEndsOnAQuestionAskedSinceTheSend(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	record := kovan.Sent{ID: "A1", Skip: 0, Message: "Merge it.", Before: sent}
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Merge it."}
`
	answer, outcome := record.Check("claude", kovan.Log(log), rex.Status{State: "blocked", Msg: "squash or rebase?", UpdatedAt: sent})
	assert.EqualText(t, fmt.Sprint(answer, " | ", outcome), "claude [blocked]: squash or rebase? | waiting")

	answer, outcome = record.Check("claude", kovan.Log(log), rex.Status{State: "blocked", Msg: "squash or rebase?", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", outcome), "claude [blocked]: squash or rebase? | done")
}

func TestJudgeCallsAMessageThatNeverBecameAPromptIdle(t *testing.T) {
	// "2" answered the agent's question. No UserPromptSubmit holds it.
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	record := kovan.Sent{ID: "A1", Skip: 0, Message: "2", Before: sent}
	answer, outcome := record.Check("claude", kovan.Log(""), rex.Status{State: "working", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", outcome), "claude [working] | waiting")

	answer, outcome = record.Check("claude", kovan.Log(""), rex.Status{State: "done", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", outcome), "claude [done] | idle")
}

func TestJudgeOffersTheQueuedGuessWhenNoTurnFollows(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	record := kovan.Sent{ID: "A1", Skip: 1, Message: "also run lint", Before: sent}
	// The hooks wrote PostToolBatch before UserPromptSubmit. The log
	// says queued, but no second turn comes.
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"Run the tests."}
{"hook_event_name":"PostToolBatch","prompt_id":"p1"}
{"hook_event_name":"UserPromptSubmit","prompt_id":"p1","prompt":"also run lint"}
{"hook_event_name":"Stop","prompt_id":"p1","last_assistant_message":"Tests and lint pass."}
`
	answer, outcome := record.Check("claude", kovan.Log(log), rex.Status{State: "done", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", outcome), "claude [done]\nTests and lint pass. | idle")

	// Then a next turn runs. The guess is not idle any more.
	answer, outcome = record.Check("claude", kovan.Log(log), rex.Status{State: "working", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", outcome), "claude [done]\nTests and lint pass. | waiting")
}

func TestClaudeHooksAppendEachEventToTheLog(t *testing.T) {
	command := `L=\"$HOME/.kovan/turns/A1.ndjson\" && mkdir -p \"$(dirname \"$L\")\" && ` +
		`jq -c '{hook_event_name, prompt_id, agent_id, prompt, last_assistant_message}' | ` +
		`flock \"$L.lock\" sh -c 'cat >> \"$1\"' sh \"$L\" || true`
	hook := `[{"hooks":[{"type":"command","command":"` + command + `"}]}]`
	argv := kovan.Claude("fix item 4", ".kovan/turns/A1.ndjson")
	assert.EqualText(t, argv[3], "--settings")
	assert.EqualText(t, argv[4],
		`{"hooks":{"PostToolBatch":`+hook+`,"Stop":`+hook+`,"StopFailure":`+hook+`,"UserPromptSubmit":`+hook+`}}`)
}

func TestReplyToAnIdleAgentAfterEarlierTurns(t *testing.T) {
	// A new message gets a new turn id. Earlier turns do not make it look
	// queued, even with no tool batch.
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Run the tests."}
{"hook_event_name":"Stop","prompt_id":"a1","last_assistant_message":"All tests pass."}
{"hook_event_name":"UserPromptSubmit","prompt_id":"b1","prompt":"Say hi."}
{"hook_event_name":"Stop","prompt_id":"b1","last_assistant_message":"hi"}
`
	reply, step := kovan.Log(log).Reply(2, "Say hi.")
	assert.EqualText(t, fmt.Sprint(step, reply), "ended hi")
}

func TestJudgeEndsOnAFailedTurn(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	record := kovan.Sent{ID: "A1", Skip: 0, Message: "Fix the build.", Before: sent}
	log := `{"hook_event_name":"UserPromptSubmit","prompt_id":"a1","prompt":"Fix the build."}
{"hook_event_name":"StopFailure","prompt_id":"a1"}
`
	answer, outcome := record.Check("claude", kovan.Log(log), rex.Status{State: "idle", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", outcome), "claude [failed]\n(the turn failed) | done")
}
