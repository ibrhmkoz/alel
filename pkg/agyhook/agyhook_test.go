package agyhook_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/agyhook"
	"github.com/ibrhmkoz/alel/pkg/assert"
)

// The logs below follow what agy 1.6.1 wrote on a VM on 2026-12-20,
// cut to the fields Reply reads.

func ExampleAgent_Reply() {
	// ECHO and FOXTROT came while the story turn ran. They waited for it
	// to end, then started one turn together.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Write a story. End with DELTA.","steps":3,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Write a story. End with DELTA.","reply":"...DELTA"}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Then reply with only the word ECHO.\nThen reply with only the word FOXTROT.","steps":5,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Then reply with only the word ECHO.\nThen reply with only the word FOXTROT.","reply":"ECHO\nFOXTROT"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 1, "Then reply with only the word FOXTROT.")
	fmt.Printf("%v %q\n", progress, reply)
	// Output: ended "ECHO\nFOXTROT"
}

func TestReplyToAMessageAnIdleAgentTook(t *testing.T) {
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","reply":"All tests pass."}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Say hi.","steps":5,"by":"USER_INPUT"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 2, "Say hi.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "running ")

	log += `{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Say hi.","reply":"hi"}
`
	reply, progress = agyhook.Agent{}.Reply(log, 2, "Say hi.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), "ended hi false")
}

func TestAMessageWaitsOutToolCallsToo(t *testing.T) {
	// Unlike Claude Code, agy does not take a queued message at a tool
	// call. HOTEL came while the sleep ran. It started a turn of its own.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run sleep 8, then reply with only the word GOLF.","steps":8,"by":"USER_INPUT"}
`
	_, progress := agyhook.Agent{}.Reply(log, 1, "Also reply with the word HOTEL.")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	log += `{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run sleep 8, then reply with only the word GOLF.","reply":"GOLF"}
`
	_, progress = agyhook.Agent{}.Reply(log, 1, "Also reply with the word HOTEL.")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	log += `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Also reply with the word HOTEL.","steps":11,"by":"USER_INPUT"}
`
	_, progress = agyhook.Agent{}.Reply(log, 1, "Also reply with the word HOTEL.")
	assert.EqualText(t, fmt.Sprint(progress), "running")

	log += `{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Also reply with the word HOTEL.","reply":"HOTEL"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 1, "Also reply with the word HOTEL.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended HOTEL")
}

func TestQueuedMessagesShareTheNextTurn(t *testing.T) {
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Write a story. End with DELTA.","steps":3,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Write a story. End with DELTA.","reply":"...DELTA"}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Then reply with only the word ECHO.\nThen reply with only the word FOXTROT.","steps":5,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Then reply with only the word ECHO.\nThen reply with only the word FOXTROT.","reply":"ECHO\nFOXTROT"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 1, "Then reply with only the word ECHO.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended ECHO\nFOXTROT")

	// A message must be whole lines of the turn's input.
	_, progress = agyhook.Agent{}.Reply(log, 1, "Then reply with only the word")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
	_, progress = agyhook.Agent{}.Reply(log, 1, "ECHO.\nThen reply")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
}

func TestAMessageSentImmediatelyJoinsTheRunningTurn(t *testing.T) {
	// With Send Immediately, JULIET joined the INDIA turn after its first
	// command. The turn's input changed to JULIET.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run two commands, then reply with only the word INDIA.","steps":13,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Also reply with the word JULIET.","reply":"INDIA\nJULIET"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 1, "Also reply with the word JULIET.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended INDIA\nJULIET")
	reply, progress = agyhook.Agent{}.Reply(log, 0, "Run two commands, then reply with only the word INDIA.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended INDIA\nJULIET")
}

func TestAStrangersSteerIsNoReplyToAQueuedMessage(t *testing.T) {
	// "Run lint" waits in the queue. Someone else sent "Also add docs"
	// immediately. It joined the running turn.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Fix the build.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Also add docs.","reply":"Fixed the build and added docs."}
`
	_, progress := agyhook.Agent{}.Reply(log, 1, "Run lint.")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	// The same turn, its input changed only by spaces, did not take a
	// message with its words.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run lint.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run lint.  \r\n","reply":"Lint is clean."}
`
	_, progress = agyhook.Agent{}.Reply(log, 1, "Run lint.")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
}

func TestAStopWithNoReplySaysSo(t *testing.T) {
	// The turn ended on a tool call. Or agy changed its transcript.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Delete the temp files.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Delete the temp files.","reason":"NO_TOOL_CALL","error":""}
`
	reply, progress := agyhook.Agent{}.Reply(log, 0, "Delete the temp files.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), "ended (no reply in agy's transcript) false")

	// An empty answer is a reply.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Delete the temp files.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Delete the temp files.","reply":""}
`
	reply, progress = agyhook.Agent{}.Reply(log, 0, "Delete the temp files.")
	assert.EqualText(t, fmt.Sprintf("%v %q", progress, reply), `ended ""`)
}

func TestAWakeupTurnIsNoReply(t *testing.T) {
	// A background command ended while "go on" waited behind it. agy woke
	// up for it. That turn carries the input of the last message, the
	// first "go on".
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"go on","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"go on","reply":"Started the build in the background."}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"go on","steps":4,"by":"PLANNER_RESPONSE"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"go on","reply":"The build finished."}
`
	_, progress := agyhook.Agent{}.Reply(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	log += `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"go on","steps":7,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"go on","reply":"Deployed."}
`
	reply, progress := agyhook.Agent{}.Reply(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended Deployed.")
}

func TestAWakeupAfterEscIsNoReply(t *testing.T) {
	// Esc cut the parser turn before agy answered. It has no stop. The
	// transcript still ends with that message. So the wakeup turn after it
	// looks started by the user. It starts at the same step, though.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Refactor the parser.","steps":26,"by":"USER_INPUT"}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Refactor the parser.","steps":26,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Refactor the parser.","reply":"The background build finished."}
`
	reply, progress := agyhook.Agent{}.Reply(log, 0, "Refactor the parser.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "running ")

	// Esc cut a turn while it viewed a file. The wakeup came after that
	// step.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Refactor the parser.","steps":26,"by":"USER_INPUT"}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Refactor the parser.","steps":29,"by":"VIEW_FILE"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Refactor the parser.","reply":"The background build finished."}
`
	reply, progress = agyhook.Agent{}.Reply(log, 1, "Refactor the parser.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "unseen ")
}

func TestAMessageSentImmediatelyIntoAWakeupTurn(t *testing.T) {
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run the build in the background.","steps":2,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run the build in the background.","reply":"Started."}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run the build in the background.","steps":5,"by":"PLANNER_RESPONSE"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Then deploy it.","reply":"Built and deployed."}
`
	reply, progress := agyhook.Agent{}.Reply(log, 3, "Then deploy it.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended Built and deployed.")
}

func TestATurnThatRanWhenTheMessageCameIsNotItsReply(t *testing.T) {
	// "yes" is a line of the question turn's input. That turn ran when
	// "yes" was sent, and its input did not change. So it did not take it.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Pick one and explain:\nyes\nno","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Pick one and explain:\nyes\nno","reply":"I pick yes because..."}
`
	_, progress := agyhook.Agent{}.Reply(log, 1, "yes")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	// The same goes for the same words, queued behind themselves.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"continue","steps":1,"by":"USER_INPUT"}
`
	_, progress = agyhook.Agent{}.Reply(log, 1, "continue")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	log += `{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"continue","reply":"first"}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"continue","steps":3,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"continue","reply":"second"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 1, "continue")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended second")
}

func TestReplyToATurnThatFailed(t *testing.T) {
	// The transcript's last answer was an older turn's. The hook left it
	// out.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Reply with only the word SIERRA.","steps":5,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Reply with only the word SIERRA.","reason":"ERROR","error":"generating and executing: request failed: Forbidden"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 0, "Reply with only the word SIERRA.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), "ended generating and executing: request failed: Forbidden true")

	// The error wins over an answer the turn gave before it failed.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Fix the build.","steps":5,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Fix the build.","reason":"MAX_TOKEN_BUDGET_EXCEEDED","error":"token budget exceeded","reply":"Fixing the first file."}
`
	reply, progress = agyhook.Agent{}.Reply(log, 0, "Fix the build.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), "ended token budget exceeded true")

	// ERROR fails the turn even with no error text.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Fix the build.","steps":5,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Fix the build.","reason":"ERROR","error":""}
`
	reply, progress = agyhook.Agent{}.Reply(log, 0, "Fix the build.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), "ended (the turn failed) true")
}

func TestSubagentsAreNotTheMainTurn(t *testing.T) {
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Ask a subagent for TANGO, then reply UNIFORM.","steps":39,"by":"USER_INPUT"}
{"event":"start","conversationId":"s1","rootConversationId":"c1","input":"","steps":1,"by":"SYSTEM_MESSAGE"}
{"event":"stop","conversationId":"s1","rootConversationId":"c1","input":"","reply":"Sent TANGO."}
`
	reply, progress := agyhook.Agent{}.Reply(log, 0, "Ask a subagent for TANGO, then reply UNIFORM.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "running ")

	log += `{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Ask a subagent for TANGO, then reply UNIFORM.","reply":"UNIFORM"}
`
	reply, progress = agyhook.Agent{}.Reply(log, 0, "Ask a subagent for TANGO, then reply UNIFORM.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended UNIFORM")
}

func TestAnotherConversationDoesNotBreakATurn(t *testing.T) {
	// The hooks log only for the agy that Command started. Still, the turns
	// of another conversation must not mix with the main one's.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"go on","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"go on","reply":"Started the build in the background."}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"go on","steps":4,"by":"PLANNER_RESPONSE"}
{"event":"start","conversationId":"n1","rootConversationId":"n1","input":"Review the build log.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"n1","rootConversationId":"n1","input":"Review the build log.","reply":"No errors."}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"go on","reply":"The build finished. A review found no errors."}
`
	_, progress := agyhook.Agent{}.Reply(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
}

func TestASubagentIsNoTurnEvenWithTheMessage(t *testing.T) {
	// The main turn ran when "Review the PR." came. Two subagents got the
	// same words as their task.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Start a subagent.","steps":1,"by":"USER_INPUT"}
{"event":"start","conversationId":"a7f3","rootConversationId":"c1","input":"Review the PR.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"a7f3","rootConversationId":"c1","input":"Review the PR.","reply":"Looks good."}
{"event":"start","conversationId":"f2e1","rootConversationId":"c1","input":"Review the PR.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"f2e1","rootConversationId":"c1","input":"Review the PR.","reply":"Approved."}
`
	_, progress := agyhook.Agent{}.Reply(log, 1, "Review the PR.")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
}

func TestATurnAfterCompactionStartsAtFewerSteps(t *testing.T) {
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Summarize the repo.","steps":40,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Summarize the repo.","reply":"A Go CLI."}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Now list its packages.","steps":3,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Now list its packages.","reply":"kovan, petek, rex"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 2, "Now list its packages.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended kovan, petek, rex")

	// After compaction a user's turn may start at the step count of the
	// turn before. That turn ended. So this is no wakeup after Esc.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Summarize the repo.","steps":3,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Summarize the repo.","reply":"A Go CLI."}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Now list its packages.","steps":3,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Now list its packages.","reply":"kovan, petek, rex"}
`
	reply, progress = agyhook.Agent{}.Reply(log, 2, "Now list its packages.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), "ended kovan, petek, rex false")

	// Esc cut the summary turn. Compaction ran before the next message.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Summarize the repo.","steps":40,"by":"USER_INPUT"}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Now list its packages.","steps":3,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Now list its packages.","reply":"kovan, petek, rex"}
`
	reply, progress = agyhook.Agent{}.Reply(log, 1, "Now list its packages.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended kovan, petek, rex")
}

func TestReplyMatchesTheMessageAsAgyGotIt(t *testing.T) {
	// agy keeps a paste as it was typed. A sender may drop trailing
	// newlines.
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Two lines follow; reply with only their words joined by a dash.\nPING\nPANG","steps":19,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Two lines follow; reply with only their words joined by a dash.\nPING\nPANG","reply":"PING-PANG"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 0, "Two lines follow; reply with only their words joined by a dash.\nPING\nPANG\n")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended PING-PANG")
	_, progress = agyhook.Agent{}.Reply(log, 0, "  Two lines follow; reply with only their words joined by a dash.\r\nPING \nPANG")
	assert.EqualText(t, fmt.Sprint(progress), "ended")
	_, progress = agyhook.Agent{}.Reply(log, 0, "PING\nPONG")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
	_, progress = agyhook.Agent{}.Reply(log, 0, "\n")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	// A blank message is in no input, even one with a blank line.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Fix this:\n\npanic: nil map","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Fix this:\n\npanic: nil map","reply":"Fixed."}
`
	_, progress = agyhook.Agent{}.Reply(log, 0, " ")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
	_, progress = agyhook.Agent{}.Reply(log, 0, "panic: nil map")
	assert.EqualText(t, fmt.Sprint(progress), "ended")
}

func TestABrokenLineKeepsItsPlace(t *testing.T) {
	log := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","steps":1,"by":"USER_INPUT"}
not json
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","reply":"All tests pass."}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","steps":4,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","rep`
	reply, progress := agyhook.Agent{}.Reply(log, 0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended All tests pass.")
	reply, progress = agyhook.Agent{}.Reply(log, 3, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "running ")
}

func TestAStopWithNoStartIsNoReply(t *testing.T) {
	// The start line was lost.
	log := `{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","reply":"All tests pass."}
`
	_, progress := agyhook.Agent{}.Reply(log, 0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")

	// "go on" joined the story turn. A wakeup whose start was lost came
	// after a second "go on". It carries the stale input.
	log = `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Write a story.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"go on","reply":"...the end."}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"go on","reply":"The build finished."}
`
	_, progress = agyhook.Agent{}.Reply(log, 2, "go on")
	assert.EqualText(t, fmt.Sprint(progress), "unseen")
}

func TestAnOlderAgyWithNoRootIDIsTheMainTurn(t *testing.T) {
	log := `{"event":"start","conversationId":"c1","input":"Say hi.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","input":"Say hi.","reply":"hi"}
`
	reply, progress := agyhook.Agent{}.Reply(log, 0, "Say hi.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended hi")
}

func TestTurnsAroundTheMessageDoNotChangeItsReply(t *testing.T) {
	queue := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Write a story.","steps":3,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Write a story.","reply":"...DELTA"}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Then reply ECHO.\nThen reply FOXTROT.","steps":5,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Then reply ECHO.\nThen reply FOXTROT.","reply":"ECHO FOXTROT"}
`
	steer := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run two commands.","steps":13,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Also run lint.","reply":"Both ran. Lint is clean."}
`
	failed := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Fix the build.","steps":20,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Fix the build.","reason":"ERROR","error":"quota reached"}
`
	earlier := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Earlier work.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Earlier work.","reply":"done before"}
{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Earlier work.","steps":2,"by":"PLANNER_RESPONSE"}
`
	later := `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Later work.","steps":90,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Later work.","reply":"done after"}
`
	cases := []struct {
		log     string
		skip    int
		message string
	}{
		{queue, 1, "Then reply ECHO."},
		{queue, 1, "Then reply FOXTROT."},
		{steer, 1, "Also run lint."},
		{steer, 0, "Run two commands."},
		{failed, 0, "Fix the build."},
	}
	for _, c := range cases {
		reply, progress := agyhook.Agent{}.Reply(c.log, c.skip, c.message)
		want := fmt.Sprint(progress, " ", reply)
		reply, progress = agyhook.Agent{}.Reply(earlier+c.log, c.skip+3, c.message)
		assert.EqualText(t, fmt.Sprint(progress, " ", reply), want)
		reply, progress = agyhook.Agent{}.Reply(c.log+later, c.skip, c.message)
		assert.EqualText(t, fmt.Sprint(progress, " ", reply), want)
	}
}

func TestCommandRunsAgyUnattended(t *testing.T) {
	agy := agyhook.Agent{}
	assert.EqualText(t, fmt.Sprintf("%q", agy.Command("-fix item 4", "")), `["agy" "--dangerously-skip-permissions" "--no-server" "-i=-fix item 4"]`)
	assert.EqualText(t, fmt.Sprintf("%q", agy.Command("", "")), `["agy" "--dangerously-skip-permissions" "--no-server"]`)
	assert.EqualText(t, fmt.Sprintf("%q", agy.Command("review PR 18", ".kovan/turns/A1.ndjson")), `["env" "AGYHOOK_LOG=.kovan/turns/A1.ndjson" "sh" "-c" "export AGYHOOK_PID=$$; exec \"$0\" \"$@\"" "agy" "--dangerously-skip-permissions" "--no-server" "-i=review PR 18"]`)
}

func TestFilesInstallAPluginWithTheHooks(t *testing.T) {
	files := agyhook.Agent{}.Files()
	assert.EqualText(t, fmt.Sprint(len(files), " ", files[".gemini/config/plugins/agyhook/plugin.json"]), `2 {"name":"agyhook"}`)
	var hooks map[string]map[string][]struct{ Type, Command string }
	if err := json.Unmarshal([]byte(files[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	stop, start := hooks["agyhook"]["Stop"], hooks["agyhook"]["PreInvocation"]
	assert.EqualText(t, fmt.Sprint(len(hooks), len(hooks["agyhook"]), len(stop), len(start), stop[0].Command == start[0].Command, " ", stop[0].Type), "1 2 1 1 true command")
}

func TestTheHookLogsTurnsThatReplyReads(t *testing.T) {
	// This runs the real hook with sh, jq, tac and flock. The payloads and
	// transcripts follow what agy 1.6.1 gave.
	for _, tool := range []string{"jq", "tac", "flock"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("the hook needs %s: %v", tool, err)
		}
	}
	var hooks map[string]map[string][]struct{ Command string }
	if err := json.Unmarshal([]byte(agyhook.Agent{}.Files()[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	command := hooks["agyhook"]["Stop"][0].Command
	home := t.TempDir()
	transcript := filepath.Join(home, "transcript_full.jsonl")
	steps := `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","content":"<USER_REQUEST>\nRun the tests.\n</USER_REQUEST>"}
`
	if err := os.WriteFile(transcript, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	payload := `{"hookEventName":"PreInvocation","conversationId":"c1","rootConversationId":"c1","lastUserInput":"Run the tests.","invocationNum":0,"initialNumSteps":1,"transcriptPath":"` + transcript + `","modelName":"auto"}`
	hook := exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=.kovan/turns/A1.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(payload)
	out, err := hook.Output()
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, string(out), "{}\n")

	// A later call of the model in the same turn logs nothing.
	steps += `{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","content":""}
{"step_index":2,"source":"MODEL","type":"GENERIC","content":"Command exited with code 0."}
`
	if err := os.WriteFile(transcript, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	payload = `{"hookEventName":"PreInvocation","conversationId":"c1","rootConversationId":"c1","lastUserInput":"Run the tests.","invocationNum":1,"initialNumSteps":3,"transcriptPath":"` + transcript + `"}`
	hook = exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=.kovan/turns/A1.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(payload)
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}

	steps += `{"step_index":3,"source":"MODEL","type":"PLANNER_RESPONSE","content":"All tests pass.\n\n\"ok\" 12"}
{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","content":""}
[]
`
	if err := os.WriteFile(transcript, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	payload = `{"hookEventName":"Stop","conversationId":"c1","rootConversationId":"c1","lastUserInput":"Run the tests.","terminationReason":"NO_TOOL_CALL","error":"","fullyIdle":true,"transcriptPath":"` + transcript + `"}`
	hook = exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=.kovan/turns/A1.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(payload)
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(home, ".kovan/turns/A1.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, string(log), `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","steps":1,"by":"USER_INPUT"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run the tests.","reason":"NO_TOOL_CALL","error":"","reply":"All tests pass.\n\n\"ok\" 12"}
`)
	reply, progress := agyhook.Agent{}.Reply(string(log), 0, "Run the tests.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply), "ended All tests pass.\n\n\"ok\" 12")

	// A failed turn: the last answer in the transcript is the turn before's.
	steps += `{"step_index":5,"source":"USER_EXPLICIT","type":"USER_INPUT","content":"<USER_REQUEST>\nFix the build.\n</USER_REQUEST>"}
`
	if err := os.WriteFile(transcript, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	payload = `{"hookEventName":"Stop","conversationId":"c1","rootConversationId":"c1","lastUserInput":"Fix the build.","terminationReason":"ERROR","error":"request failed: Forbidden","transcriptPath":"` + transcript + `"}`
	hook = exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=.kovan/turns/A1.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(payload)
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}
	log, err = os.ReadFile(filepath.Join(home, ".kovan/turns/A1.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	last := strings.SplitAfter(string(log), "\n")[2]
	assert.EqualText(t, last, `{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Fix the build.","reason":"ERROR","error":"request failed: Forbidden"}
`)
}

func TestTheHookLogsNothingWithoutALogFile(t *testing.T) {
	var hooks map[string]map[string][]struct{ Command string }
	if err := json.Unmarshal([]byte(agyhook.Agent{}.Files()[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	hook := exec.Command("sh", "-c", hooks["agyhook"]["Stop"][0].Command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	hook.Stdin = strings.NewReader(`{"hookEventName":"Stop","conversationId":"c1","lastUserInput":"Say hi."}`)
	out, err := hook.Output()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(string(out), len(entries)), "{}\n0")
}

func TestTheHookLogsATurnWithNoTranscript(t *testing.T) {
	for _, tool := range []string{"jq", "tac", "flock"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("the hook needs %s: %v", tool, err)
		}
	}
	var hooks map[string]map[string][]struct{ Command string }
	if err := json.Unmarshal([]byte(agyhook.Agent{}.Files()[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	hook := exec.Command("sh", "-c", hooks["agyhook"]["Stop"][0].Command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=turns.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(`{"hookEventName":"Stop","conversationId":"c1","lastUserInput":"Say hi.","transcriptPath":"/nonexistent/transcript.jsonl"}`)
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(home, "turns.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, string(log), `{"event":"stop","conversationId":"c1","rootConversationId":"","input":"Say hi.","reason":"","error":""}
`)
}

func TestTheHookTellsAWakeupFromAUsersTurn(t *testing.T) {
	for _, tool := range []string{"jq", "tac", "flock"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("the hook needs %s: %v", tool, err)
		}
	}
	var hooks map[string]map[string][]struct{ Command string }
	if err := json.Unmarshal([]byte(agyhook.Agent{}.Files()[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	command := hooks["agyhook"]["PreInvocation"][0].Command
	home := t.TempDir()
	transcript := filepath.Join(home, "transcript_full.jsonl")
	// The input has quotes, a $ and backticks. The shell must not read them.
	steps := `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","content":"<USER_REQUEST>\nRun 'make' in $HOME, not ` + "`pwd`" + `.\n</USER_REQUEST>"}
{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","content":"Started make in the background."}
`
	if err := os.WriteFile(transcript, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	payload := `{"hookEventName":"PreInvocation","conversationId":"c1","rootConversationId":"c1","lastUserInput":"Run 'make' in $HOME, not ` + "`pwd`" + `.","initialNumSteps":2,"transcriptPath":"` + transcript + `"}`
	hook := exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=turns.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(payload)
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}

	// agy wrote its last step without a newline yet.
	steps += `{"step_index":2,"source":"SYSTEM","type":"SYSTEM_MESSAGE","content":"make finished."}
{"step_index":3,"source":"MODEL","type":"PLANNER_RESPONSE","content":"make passed."}`
	if err := os.WriteFile(transcript, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	payload = `{"hookEventName":"Stop","conversationId":"c1","rootConversationId":"c1","lastUserInput":"Run 'make' in $HOME, not ` + "`pwd`" + `.","terminationReason":"NO_TOOL_CALL","transcriptPath":"` + transcript + `"}`
	hook = exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=turns.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(payload)
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(home, "turns.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, string(log), `{"event":"start","conversationId":"c1","rootConversationId":"c1","input":"Run 'make' in $HOME, not `+"`pwd`"+`.","steps":2,"by":"PLANNER_RESPONSE"}
{"event":"stop","conversationId":"c1","rootConversationId":"c1","input":"Run 'make' in $HOME, not `+"`pwd`"+`.","reason":"NO_TOOL_CALL","error":"","reply":"make passed."}
`)
}

func TestTheHookLogsOnlyForTheAgyCommandStarted(t *testing.T) {
	for _, tool := range []string{"jq", "tac", "flock"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("the hook needs %s: %v", tool, err)
		}
	}
	var hooks map[string]map[string][]struct{ Command string }
	if err := json.Unmarshal([]byte(agyhook.Agent{}.Files()[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	command := hooks["agyhook"]["Stop"][0].Command
	home := t.TempDir()
	// An agy that the agent ran from its shell inherited both variables.
	// Its hooks' parent is that agy, not the one Command started.
	hook := exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=turns.ndjson", "AGYHOOK_PID=1"}
	hook.Stdin = strings.NewReader(`{"hookEventName":"Stop","conversationId":"n1","rootConversationId":"n1","lastUserInput":"Reply PONG."}`)
	out, err := hook.Output()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(string(out), len(entries)), "{}\n0")
}

func TestTheHookLogsNothingWithoutTac(t *testing.T) {
	bin := t.TempDir()
	for _, tool := range []string{"jq", "flock", "cat", "mkdir", "dirname", "sh"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("the hook needs %s: %v", tool, err)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	var hooks map[string]map[string][]struct{ Command string }
	if err := json.Unmarshal([]byte(agyhook.Agent{}.Files()[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	hook := exec.Command("sh", "-c", hooks["agyhook"]["Stop"][0].Command)
	hook.Env = []string{"HOME=" + home, "PATH=" + bin, "AGYHOOK_LOG=turns.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(`{"hookEventName":"Stop","conversationId":"c1","lastUserInput":"Say hi."}`)
	out, err := hook.Output()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(string(out), len(entries)), "{}\n0")
}

func TestTheHookTakesALongPrettyPrintedPayload(t *testing.T) {
	for _, tool := range []string{"jq", "tac", "flock"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("the hook needs %s: %v", tool, err)
		}
	}
	var hooks map[string]map[string][]struct{ Command string }
	if err := json.Unmarshal([]byte(agyhook.Agent{}.Files()[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	// A 70 KB paste. It is more than one argument may hold.
	paste := "Reply with only the word OSCAR.\n" + strings.Repeat("filler word ", 6000)
	transcript := filepath.Join(home, "transcript_full.jsonl")
	if err := os.WriteFile(transcript, []byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","content":"<USER_REQUEST>..."}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	payload, err := json.MarshalIndent(map[string]any{"hookEventName": "PreInvocation", "conversationId": "c1", "rootConversationId": "c1", "lastUserInput": paste, "invocationNum": 0, "initialNumSteps": 1, "transcriptPath": transcript}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	hook := exec.Command("sh", "-c", hooks["agyhook"]["PreInvocation"][0].Command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=turns.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(string(payload))
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(home, "turns.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	reply, progress := agyhook.Agent{}.Reply(string(log), 0, paste)
	assert.EqualText(t, fmt.Sprint(len(paste) > 70000, " ", strings.Count(string(log), "\n"), " ", progress, " ", reply), "true 1 running ")
}

func TestTheHookTurnsOddFieldsIntoText(t *testing.T) {
	for _, tool := range []string{"jq", "tac", "flock"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("the hook needs %s: %v", tool, err)
		}
	}
	var hooks map[string]map[string][]struct{ Command string }
	if err := json.Unmarshal([]byte(agyhook.Agent{}.Files()[".gemini/config/plugins/agyhook/hooks.json"]), &hooks); err != nil {
		t.Fatal(err)
	}
	command := hooks["agyhook"]["Stop"][0].Command
	home := t.TempDir()
	transcript := filepath.Join(home, "transcript_full.jsonl")
	steps := `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","content":"<USER_REQUEST>\nFix the build.\n</USER_REQUEST>"}
`
	if err := os.WriteFile(transcript, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	// A later agy might send a number of steps as text, or an error as an
	// object.
	payload := `{"hookEventName":"PreInvocation","conversationId":"c1","rootConversationId":"c1","lastUserInput":"Fix the build.","initialNumSteps":"1","transcriptPath":"` + transcript + `"}`
	hook := exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=turns.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(payload)
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}
	payload = `{"hookEventName":"Stop","conversationId":"c1","rootConversationId":"c1","lastUserInput":"Fix the build.","terminationReason":"ERROR","error":{"code":403,"message":"Forbidden"},"transcriptPath":"` + transcript + `"}`
	hook = exec.Command("sh", "-c", command)
	hook.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "AGYHOOK_LOG=turns.ndjson", "AGYHOOK_PID=" + strconv.Itoa(os.Getpid())}
	hook.Stdin = strings.NewReader(payload)
	if _, err := hook.Output(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(home, "turns.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	reply, progress := agyhook.Agent{}.Reply(string(log), 0, "Fix the build.")
	assert.EqualText(t, fmt.Sprint(progress, " ", reply, " ", reply.Failed), `ended {"code":403,"message":"Forbidden"} true`)
}
