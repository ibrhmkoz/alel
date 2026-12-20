package kovan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
	"github.com/ibrhmkoz/alel/pkg/turn"
)

// Tab is an agent's tab on a VM. On a tab that logs its turns, Send and
// Wait pair a message with the reply to it. On any other tab, such as an
// agy tab started before ADR-0020, Wait works as petek's does.
type Tab struct {
	*petek.Tab
	name string
}

// FindTab returns the tab labeled label on VM name. An empty label means
// the VM's only agent, its one tab that is not the shell.
func FindTab(ctx context.Context, name, label string) (*Tab, error) {
	var tab *petek.Tab
	var err error
	if label != "" {
		tab, err = petek.FindTab(ctx, name, label)
	} else {
		tab, err = petek.FindTabFunc(ctx, name, func(tabs []rex.BlockInfo) (string, error) {
			return OnlyAgent(name, tabs)
		})
	}
	if err != nil {
		return nil, Hint(name, err)
	}
	return &Tab{Tab: tab, name: name}, nil
}

// Sent is what Send notes. It holds where the turn log ended when the
// message went out, and the time of the agent's last report then. Send
// keeps it on the VM. Wait may run in another process or machine.
type Sent struct {
	ID      string    `json:"id"`
	Skip    int       `json:"skip"`
	Message string    `json:"message"`
	Before  time.Time `json:"before"`
}

// Send gives the agent message, as petek's Send does. It never waits.
func (t *Tab) Send(ctx context.Context, message string) error {
	id, _, err := t.turnLog(ctx)
	if err != nil {
		return err
	}
	if id != "" {
		if err := t.mark(ctx, id, message); err != nil {
			return err
		}
	}
	return t.Tab.Send(ctx, message)
}

// mark keeps a record of where the turn log ends now.
func (t *Tab) mark(ctx context.Context, id, message string) error {
	log, err := petek.ReadFile(ctx, t.name, turnLog(id))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	status, err := t.Status(ctx)
	if err != nil {
		return err
	}
	data, err := json.Marshal(Sent{ID: id, Skip: len(turn.Lines(log)), Message: message, Before: status.UpdatedAt})
	if err != nil {
		return err
	}
	return petek.WriteFile(ctx, t.name, sentFile(t.Label()), string(data))
}

// turnLog returns the id of the tab's turn log and the agent that keeps
// it. The id is "" if the tab has none, or its agent is not one kovan
// knows. A tab started before ADR-0020 notes no agent. Only Claude's tabs
// had a log then.
func (t *Tab) turnLog(ctx context.Context) (string, Agent, error) {
	data, err := petek.ReadFile(ctx, t.name, logIDFile(t.Label()))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	id, name, _ := strings.Cut(strings.TrimSpace(data), " ")
	if name == "" {
		name = "claude"
	}
	agent, ok := agents[name]
	if !ok {
		return "", nil, nil
	}
	return id, agent, nil
}

// recall returns the record of the last Send and the agent that keeps the
// tab's log. There is none if the tab has no turn log, or a new program
// took the label since.
func (t *Tab) recall(ctx context.Context) (Sent, Agent, error) {
	id, agent, err := t.turnLog(ctx)
	if id == "" || err != nil {
		return Sent{}, nil, err
	}
	data, err := petek.ReadFile(ctx, t.name, sentFile(t.Label()))
	if errors.Is(err, os.ErrNotExist) {
		return Sent{}, nil, nil
	}
	if err != nil {
		return Sent{}, nil, err
	}
	var record Sent
	if json.Unmarshal([]byte(data), &record) != nil || record.ID != id {
		return Sent{}, nil, nil
	}
	return record, agent, nil
}

// Answer is how the tab stands after Wait. Text is the agent's reply,
// when Wait could pair it with the message.
type Answer struct {
	rex.BlockInfo
	Text string
}

func (a Answer) String() string {
	if a.Text == "" {
		return a.BlockInfo.String()
	}
	return a.BlockInfo.String() + "\n" + a.Text
}

const pollPause = 2 * time.Second //alel:ignore a pause changes no result

// Wait waits for the reply to the last Send. It reads the tab's turn log.
// A question that blocks the agent ends it too. No reply comes until
// someone answers. With no record of a Send, Wait is petek's.
func (t *Tab) Wait(ctx context.Context) (Answer, error) {
	record, agent, err := t.recall(ctx)
	if err != nil {
		return Answer{}, err
	}
	if agent == nil {
		info, err := t.Tab.Wait(ctx)
		return Answer{BlockInfo: info}, err
	}
	watch := Watch{Label: t.Label(), Before: record.Before}
	for {
		// The log is read after the status. So it holds every event
		// that came before that status.
		status, err := t.Status(ctx)
		if err != nil {
			return Answer{}, err
		}
		log, err := petek.ReadFile(ctx, t.name, turnLog(record.ID))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Answer{}, err
		}
		reply, progress := agent.Reply(log, record.Skip, record.Message)
		if answer, over := watch.Look(reply, progress, status); over {
			return answer, nil
		}
		select {
		case <-ctx.Done():
			return Answer{}, fmt.Errorf("%s: %w", t.Label(), ctx.Err())
		case <-time.After(pollPause):
		}
	}
}

// Watch tells when the wait for the reply to a Send is over. It takes one
// look at the tab at a time.
type Watch struct {
	Label string
	// Before is the time of the agent's last report when the message went
	// out. See Sent.
	Before time.Time
	quiet  int // looks in a row that found the agent idle
}

// Look takes one look at the tab: what its turn log says about the
// message, and its status. It returns how the tab stands, and true once
// that is the answer. An agent idle since the Send, with no end for the
// message in the log, ends the wait too (ADR-0018). Look trusts that on
// two looks in a row. Between two turns the agent looks idle for a moment.
// A guessed reply needs five, since a queued turn may start late. So does
// a turn the log says runs, since its stop may come late (ADR-0020).
func (w *Watch) Look(reply turn.Reply, progress turn.Progress, status rex.Status) (Answer, bool) {
	if progress == turn.Ended {
		return w.replied(reply, ""), true
	}
	newer := status.UpdatedAt.After(w.Before)
	if newer && status.State == "blocked" {
		return Answer{Label: w.Label, Status: status}, true
	}
	w.quiet++
	if !newer || status.State == "working" {
		w.quiet = 0
	}
	if progress == turn.Queued {
		return w.replied(reply, "guessed reply"), w.quiet >= 5
	}
	if progress == turn.Running {
		return Answer{Label: w.Label, Status: status}, w.quiet >= 5
	}
	return Answer{Label: w.Label, Status: status}, w.quiet >= 2
}

func (w *Watch) replied(reply turn.Reply, note string) Answer {
	state := "done"
	if reply.Failed {
		state = "failed"
	}
	return Answer{Label: w.Label, Status: rex.Status{State: state, Msg: note}, Text: reply.String()}
}

// ReadFile returns file on VM name. See petek.ReadFile. A stopped VM
// gets the hint FindTab gives.
func ReadFile(ctx context.Context, name, file string) (string, error) {
	content, err := petek.ReadFile(ctx, name, file)
	return content, Hint(name, err)
}

// Hint adds to err the kovan command that fixes it, if there is one.
func Hint(name string, err error) error {
	if errors.Is(err, petek.ErrStopped) {
		return fmt.Errorf("%w: kovan up %s", err, name)
	}
	return err
}

const shellTab = "shell"

// OnlyAgent picks the label of the VM's only agent from its tabs: the one
// tab that is not the shell.
func OnlyAgent(name string, tabs []rex.BlockInfo) (string, error) {
	var agents []string
	for _, t := range tabs {
		if t.Label != shellTab {
			agents = append(agents, t.Label)
		}
	}
	switch len(agents) {
	case 0:
		return "", fmt.Errorf("%w: %s has no agent: kovan run %s AGENT", petek.ErrNoTab, name, name)
	case 1:
		return agents[0], nil
	}
	return "", fmt.Errorf("%s has agents %s: name one", name, strings.Join(agents, ", "))
}
