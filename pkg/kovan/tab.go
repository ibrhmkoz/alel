package kovan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	// sent holds a record of each tab's last Send. Wait may be a new
	// process on the same machine. Empty keeps no records.
	sent string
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
	return &Tab{Tab: tab, name: name, sent: sentDir()}, nil
}

func sentDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "kovan", "sent")
}

// sentRecord is where the turn log ended when a message went out. Before
// is the time of the agent's last report then.
type sentRecord struct {
	ID      string    `json:"id"`
	Skip    int       `json:"skip"`
	Message string    `json:"message"`
	Before  time.Time `json:"before"`
}

// Send gives the agent message, as petek's Send does. It never waits.
func (t *Tab) Send(ctx context.Context, message string) error {
	record, err := t.mark(ctx, message)
	if err != nil {
		return err
	}
	if err := t.keep(record); err != nil {
		return err
	}
	return t.Tab.Send(ctx, message)
}

// mark notes where the tab's turn log ends now. A tab with no log gets an
// empty record.
func (t *Tab) mark(ctx context.Context, message string) (sentRecord, error) {
	id, err := t.logID(ctx)
	if id == "" || err != nil {
		return sentRecord{}, err
	}
	log, err := petek.ReadFile(ctx, t.name, turnLog(id))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return sentRecord{}, err
	}
	status, err := t.Status(ctx)
	if err != nil {
		return sentRecord{}, err
	}
	return sentRecord{ID: id, Skip: lines(log), Message: message, Before: status.UpdatedAt}, nil
}

// logID returns the id of the tab's turn log, or "" if it has none.
func (t *Tab) logID(ctx context.Context) (string, error) {
	id, err := petek.ReadFile(ctx, t.name, tabLog(t.Label()))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(id), err
}

func (t *Tab) recordFile() string { return filepath.Join(t.sent, t.name, t.Label()+".json") }

// keep saves record. See keepAt.
func (t *Tab) keep(record sentRecord) error {
	if t.sent == "" {
		return nil
	}
	return keepAt(t.recordFile(), record)
}

// keepAt saves record in file. An empty record removes file. Else Wait
// would pair the next reply with an older message.
func keepAt(file string, record sentRecord) error {
	if record.ID == "" {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	// A failed MkdirAll makes WriteFile fail too, with the same cause.
	_ = os.MkdirAll(filepath.Dir(file), 0o700)
	return os.WriteFile(file, data, 0o600)
}

// recall returns the record of the last Send.
func (t *Tab) recall() (sentRecord, bool) {
	if t.sent == "" {
		return sentRecord{}, false
	}
	return recallAt(t.recordFile())
}

// recallAt reads the record in file. A missing or torn record is none.
func recallAt(file string) (sentRecord, bool) {
	var record sentRecord
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &record) != nil {
		return sentRecord{}, false
	}
	return record, record.ID != ""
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
// A question that blocks the agent ends it too, since no reply comes
// until someone answers. A user who interrupts the turn leaves no end in
// the log. Wait then waits for the next turn. With no record of a Send,
// or a tab started since, Wait is petek's.
func (t *Tab) Wait(ctx context.Context) (Answer, error) {
	record, ok := t.recall()
	if ok {
		id, err := t.logID(ctx)
		if err != nil {
			return Answer{}, err
		}
		ok = id == record.ID
	}
	if !ok {
		info, err := t.Tab.Wait(ctx)
		return Answer{BlockInfo: info}, err
	}
	for {
		log, err := petek.ReadFile(ctx, t.name, turnLog(record.ID))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Answer{}, err
		}
		if reply, ok := replyTo(log, record.Skip, record.Message); ok {
			state := "done"
			if reply.Failed {
				state = "failed"
			}
			return Answer{Label: t.Label(), Status: rex.Status{State: state}, Text: reply.String()}, nil
		}
		status, err := t.Status(ctx)
		if err != nil {
			return Answer{}, err
		}
		if status.State == "blocked" && status.UpdatedAt.After(record.Before) {
			return Answer{Label: t.Label(), Status: status}, nil
		}
		select {
		case <-ctx.Done():
			return Answer{}, fmt.Errorf("%s: %w", t.Label(), ctx.Err())
		case <-time.After(pollPause):
		}
	}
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
