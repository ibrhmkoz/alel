package kovan_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/rex"
	"github.com/ibrhmkoz/alel/pkg/turn"
)

func TestWatchEndsOnTheReply(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Before: sent}
	answer, over := watch.Look(turn.Reply{}, turn.Running, rex.Status{State: "working", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [working] | false")

	// A background shell keeps the status working after the turn ends.
	answer, over = watch.Look(turn.Reply{Text: "All tests pass."}, turn.Ended, rex.Status{State: "working", Msg: "1 shell still running", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done]\nAll tests pass. | true")
}

func TestWatchEndsOnAFailedTurn(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "agy", Before: sent}
	answer, over := watch.Look(turn.Reply{Text: "request failed: Forbidden", Failed: true}, turn.Ended, rex.Status{State: "idle", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "agy [failed]\nrequest failed: Forbidden | true")
}

func TestWatchEndsOnAQuestionAskedSinceTheSend(t *testing.T) {
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Before: sent}
	// The question was there before the Send. It is not the answer.
	answer, over := watch.Look(turn.Reply{}, turn.Running, rex.Status{State: "blocked", Msg: "squash or rebase?", UpdatedAt: sent})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [blocked]: squash or rebase? | false")

	answer, over = watch.Look(turn.Reply{}, turn.Running, rex.Status{State: "blocked", Msg: "squash or rebase?", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [blocked]: squash or rebase? | true")
}

func TestWatchEndsOnTwoIdleLooksInARow(t *testing.T) {
	// "2" answered the agent's question. No turn holds it. The log never
	// shows its end.
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Before: sent}
	answer, over := watch.Look(turn.Reply{}, turn.Unseen, rex.Status{State: "done", UpdatedAt: sent})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | false")

	answer, over = watch.Look(turn.Reply{}, turn.Unseen, rex.Status{State: "done", UpdatedAt: sent})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | false")

	// Idle since the Send, but once only.
	answer, over = watch.Look(turn.Reply{}, turn.Unseen, rex.Status{State: "done", UpdatedAt: sent.Add(time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | false")

	answer, over = watch.Look(turn.Reply{}, turn.Unseen, rex.Status{State: "working", UpdatedAt: sent.Add(2 * time.Second)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [working] | false")

	answer, over = watch.Look(turn.Reply{}, turn.Unseen, rex.Status{State: "done", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | false")

	answer, over = watch.Look(turn.Reply{}, turn.Unseen, rex.Status{State: "done", UpdatedAt: sent.Add(time.Minute)})
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done] | true")
}

func TestWatchOffersTheGuessWhenNoTurnFollows(t *testing.T) {
	// The log says the message waits for a next turn. None comes.
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "claude", Before: sent}
	guess := turn.Reply{Text: "Tests and lint pass."}
	idle := rex.Status{State: "done", UpdatedAt: sent.Add(time.Minute)}
	for range 4 {
		answer, over := watch.Look(guess, turn.Queued, idle)
		assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done]: guessed reply\nTests and lint pass. | false")
	}
	answer, over := watch.Look(guess, turn.Queued, idle)
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "claude [done]: guessed reply\nTests and lint pass. | true")
}

func TestWatchAfterEscGivesTheStatusAlone(t *testing.T) {
	// Esc cut the turn that took the message. No stop comes.
	sent := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	watch := kovan.Watch{Label: "agy", Before: sent}
	// The log says the turn runs. Look waits five idle looks for its stop.
	idle := rex.Status{State: "idle", Msg: "interrupted", UpdatedAt: sent.Add(time.Minute)}
	for range 4 {
		answer, over := watch.Look(turn.Reply{}, turn.Running, idle)
		assert.EqualText(t, fmt.Sprint(answer, " | ", over), "agy [idle]: interrupted | false")
	}
	answer, over := watch.Look(turn.Reply{}, turn.Running, idle)
	assert.EqualText(t, fmt.Sprint(answer, " | ", over), "agy [idle]: interrupted | true")
}
