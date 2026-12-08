package kovan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/pkg/claudehook"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// Tab is an agent's tab on a VM. On a tab that logs its turns, Send and
// Wait pair a message with the reply to it. On any other tab, Wait works
// as petek's does.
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
	id, err := t.logID(ctx)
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
	data, err := json.Marshal(Sent{ID: id, Skip: claudehook.Log(log).Lines(), Message: message, Before: status.UpdatedAt})
	if err != nil {
		return err
	}
	return petek.WriteFile(ctx, t.name, sentFile(t.Label()), string(data))
}

// logID returns the id of the tab's turn log, or "" if it has none.
func (t *Tab) logID(ctx context.Context) (string, error) {
	id, err := petek.ReadFile(ctx, t.name, logIDFile(t.Label()))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(id), err
}

// recall returns the record of the last Send. There is none if the tab
// has no turn log, or a new program took the label since.
func (t *Tab) recall(ctx context.Context) (Sent, bool, error) {
	id, err := t.logID(ctx)
	if id == "" || err != nil {
		return Sent{}, false, err
	}
	data, err := petek.ReadFile(ctx, t.name, sentFile(t.Label()))
	if errors.Is(err, os.ErrNotExist) {
		return Sent{}, false, nil
	}
	if err != nil {
		return Sent{}, false, err
	}
	var record Sent
	if json.Unmarshal([]byte(data), &record) != nil {
		return Sent{}, false, nil
	}
	return record, record.ID == id, nil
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
	record, ok, err := t.recall(ctx)
	if err != nil {
		return Answer{}, err
	}
	if !ok {
		info, err := t.Tab.Wait(ctx)
		return Answer{BlockInfo: info}, err
	}
	watch := Watch{Label: t.Label(), Sent: record}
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
		if answer, over := watch.Look(claudehook.Log(log), status); over {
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
	Sent  Sent
	quiet int // looks in a row that found the agent idle
}

// Look takes one look at the tab's turn log and status. It returns how
// the tab stands, and true once that is the answer. An agent idle since
// the Send, with no end for the message in the log, ends the wait too
// (ADR-0018). Look trusts that on two looks in a row. Between two turns
// the agent looks idle for a moment. A guessed reply needs five, since a
// queued turn may start late.
func (w *Watch) Look(log claudehook.Log, status rex.Status) (Answer, bool) {
	reply, progress := log.Reply(w.Sent.Skip, w.Sent.Message)
	if progress == claudehook.Ended {
		return w.replied(reply, ""), true
	}
	newer := status.UpdatedAt.After(w.Sent.Before)
	if newer && status.State == "blocked" {
		return Answer{Label: w.Label, Status: status}, true
	}
	w.quiet++
	if !newer || status.State == "working" {
		w.quiet = 0
	}
	if progress == claudehook.Queued {
		return w.replied(reply, "guessed reply"), w.quiet >= 5
	}
	return Answer{Label: w.Label, Status: status}, w.quiet >= 2
}

func (w *Watch) replied(reply claudehook.Reply, note string) Answer {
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
