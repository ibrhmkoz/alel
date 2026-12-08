package kovan_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/claudehook"
	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

func TestWatchEndsOnTheReply(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Sent: kovan.Sent{Skip: 0, Message: "Run the tests.", Before: sent}}
	log := claudehook.Log(`{"hook_event_name":"UserPromptSubmit","prompt":"Run the tests."}
`)
	answer, over := watch.Look(log, rex.Status{State: "working", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [working] | false")

	// A background shell keeps the status working after the turn ends.
	log += `{"hook_event_name":"Stop","last_assistant_message":"All tests pass."}
`
	answer, over = watch.Look(log, rex.Status{State: "working", Msg: "1 shell still running", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done]\nAll tests pass. | true")
}

func TestWatchEndsOnAFailedTurn(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Sent: kovan.Sent{Skip: 0, Message: "Fix the build.", Before: sent}}
	log := claudehook.Log(`{"hook_event_name":"UserPromptSubmit","prompt":"Fix the build."}
{"hook_event_name":"StopFailure","last_assistant_message":"API Error: Rate limit reached"}
`)
	answer, over := watch.Look(log, rex.Status{State: "idle", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [failed]\nAPI Error: Rate limit reached | true")
}

func TestWatchEndsOnAQuestionAskedSinceTheSend(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Sent: kovan.Sent{Skip: 0, Message: "Merge it.", Before: sent}}
	log := claudehook.Log(`{"hook_event_name":"UserPromptSubmit","prompt":"Merge it."}
`)
	// The question was there before the Send. It is not the answer.
	answer, over := watch.Look(log, rex.Status{State: "blocked", Msg: "squash or rebase?", UpdatedAt: sent})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [blocked]: squash or rebase? | false")

	answer, over = watch.Look(log, rex.Status{State: "blocked", Msg: "squash or rebase?", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [blocked]: squash or rebase? | true")
}

func TestWatchEndsOnTwoIdleLooksInARow(t *testing.T) {
	// "2" answered the agent's question. No prompt holds it. The log
	// never shows its end.
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Sent: kovan.Sent{Skip: 0, Message: "2", Before: sent}}
	answer, over := watch.Look("", rex.Status{State: "done", UpdatedAt: sent})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | false")

	answer, over = watch.Look("", rex.Status{State: "done", UpdatedAt: sent})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | false")

	// Idle since the Send, but once only.
	answer, over = watch.Look("", rex.Status{State: "done", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | false")

	answer, over = watch.Look("", rex.Status{State: "working", UpdatedAt: sent.Add(2 * time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [working] | false")

	answer, over = watch.Look("", rex.Status{State: "done", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | false")

	answer, over = watch.Look("", rex.Status{State: "done", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | true")
}

func TestWatchOffersTheGuessWhenNoTurnFollows(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Sent: kovan.Sent{Skip: 1, Message: "also run lint", Before: sent}}
	// The hooks wrote PostToolBatch before UserPromptSubmit. The log says
	// the message waits for a next turn. None comes.
	log := claudehook.Log(`{"hook_event_name":"UserPromptSubmit","prompt":"Run the tests."}
{"hook_event_name":"PostToolBatch"}
{"hook_event_name":"UserPromptSubmit","prompt":"also run lint"}
{"hook_event_name":"Stop","last_assistant_message":"Tests and lint pass."}
`)
	idle := rex.Status{State: "done", UpdatedAt: sent.Add(time.Minute)}
	for range 4 {
		answer, over := watch.Look(log, idle)
		assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done]: guessed reply\nTests and lint pass. | false")
	}
	answer, over := watch.Look(log, idle)
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done]: guessed reply\nTests and lint pass. | true")
}

func TestWatchAfterEscGivesTheStatusAlone(t *testing.T) {
	// Esc cut the turn that took the message. No Stop comes.
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Sent: kovan.Sent{Skip: 0, Message: "Refactor the parser.", Before: sent}}
	log := claudehook.Log(`{"hook_event_name":"UserPromptSubmit","prompt":"Refactor the parser."}
{"hook_event_name":"PostToolBatch"}
`)
	idle := rex.Status{State: "idle", Msg: "interrupted", UpdatedAt: sent.Add(time.Minute)}
	answer, over := watch.Look(log, idle)
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [idle]: interrupted | false")

	answer, over = watch.Look(log, idle)
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [idle]: interrupted | true")
}
