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
			return onlyAgent(name, tabs)
		})
	}
	if err != nil {
		return nil, hint(name, err)
	}
	return &Tab{Tab: tab, name: name}, nil
}

// sentRecord is where the turn log ended when a message went out. Before
// is the time of the agent's last report then. Send keeps it on the VM.
// Wait may run in another process or on another machine.
type sentRecord struct {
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
	data, err := json.Marshal(sentRecord{ID: id, Skip: lines(log), Message: message, Before: status.UpdatedAt})
	if err != nil {
		return err
	}
	return petek.WriteFile(ctx, t.name, sentLog(t.Label()), string(data))
}

// logID returns the id of the tab's turn log, or "" if it has none.
func (t *Tab) logID(ctx context.Context) (string, error) {
	id, err := petek.ReadFile(ctx, t.name, tabLog(t.Label()))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(id), err
}

// recall returns the record of the last Send. There is none if the tab
// has no turn log, or a new program took the label since.
func (t *Tab) recall(ctx context.Context) (sentRecord, bool, error) {
	id, err := t.logID(ctx)
	if id == "" || err != nil {
		return sentRecord{}, false, err
	}
	data, err := petek.ReadFile(ctx, t.name, sentLog(t.Label()))
	if errors.Is(err, os.ErrNotExist) {
		return sentRecord{}, false, nil
	}
	if err != nil {
		return sentRecord{}, false, err
	}
	var record sentRecord
	if json.Unmarshal([]byte(data), &record) != nil {
		return sentRecord{}, false, nil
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

const pollPause = 2 * time.Second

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
	quiet := false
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
		answer, done, idle := judge(t.Label(), log, record, status)
		if done || idle && quiet {
			return answer, nil
		}
		quiet = idle
		select {
		case <-ctx.Done():
			return Answer{}, fmt.Errorf("%s: %w", t.Label(), ctx.Err())
		case <-time.After(pollPause):
		}
	}
}

// judge reads one poll of the log and the status. done means answer is
// final. idle means the agent stopped since the Send with no end for the
// message in the log (ADR-0018). Wait trusts idle only on two polls in a
// row. Between two turns the agent looks idle for a moment.
func judge(label, log string, record sentRecord, status rex.Status) (answer Answer, done, idle bool) {
	reply, step := replyTo(log, record.Skip, record.Message)
	if step == ended || step == queued {
		state := "done"
		if reply.Failed {
			state = "failed"
		}
		answer = Answer{Label: label, Status: rex.Status{State: state}, Text: reply.String()}
	} else {
		answer = Answer{Label: label, Status: status}
	}
	if step == ended {
		return answer, true, false
	}
	newer := status.UpdatedAt.After(record.Before)
	if status.State == "blocked" && newer {
		return Answer{Label: label, Status: status}, true, false
	}
	return answer, false, status.State != "working" && newer
}

// ReadFile returns file on VM name. See petek.ReadFile. A stopped VM
// gets the hint FindTab gives.
func ReadFile(ctx context.Context, name, file string) (string, error) {
	content, err := petek.ReadFile(ctx, name, file)
	return content, hint(name, err)
}

func hint(name string, err error) error {
	if errors.Is(err, petek.ErrStopped) {
		return fmt.Errorf("%w: kovan up %s", err, name)
	}
	return err
}

const shellTab = "shell"

func onlyAgent(name string, tabs []rex.BlockInfo) (string, error) {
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
