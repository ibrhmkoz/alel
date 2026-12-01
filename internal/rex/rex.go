// Package rex drives the rex CLI: the hosts this machine knows, and
// sessions and terminals on those hosts.
package rex

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ibrhmkoz/allele/internal/command"
)

// Pane is a terminal in a Rex session and the program in it.
type Pane struct {
	Block  string
	Label  string
	Status Status
}

// Status is what the program in a terminal last said it was doing, by
// Rex's Program Status Protocol: idle, working, waiting, done or
// failed, with an optional message. Claude Code sends it; an empty
// State means the program sent none.
type Status struct {
	State string `json:"state"`
	Msg   string `json:"msg"`
}

// CLI runs rex commands through run.
type CLI struct {
	run command.Runner
}

// New returns a CLI that runs the rex on PATH, or through run if not nil.
func New(run command.Runner) *CLI {
	if run == nil {
		run = command.Exec
	}
	return &CLI{run: run}
}

func (c *CLI) json(ctx context.Context, v any, argv ...string) error {
	out, err := c.run(ctx, nil, append([]string{"rex"}, argv...)...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("rex %s: %w", argv[0], err)
	}
	return nil
}

// Hosts returns the labels of the hosts this machine knows.
func (c *CLI) Hosts(ctx context.Context) ([]string, error) {
	var out struct {
		Hosts []struct {
			Host struct {
				Label string `json:"label"`
			} `json:"host"`
		} `json:"hosts"`
	}
	if err := c.json(ctx, &out, "hosts", "list", "--json"); err != nil {
		return nil, err
	}
	labels := make([]string, len(out.Hosts))
	for i, h := range out.Hosts {
		labels[i] = h.Host.Label
	}
	return labels, nil
}

// AddHost adds host label, reached by ssh to the same name.
func (c *CLI) AddHost(ctx context.Context, label string) error {
	_, err := c.run(ctx, nil, "rex", "hosts", "add", label, "ssh://"+label)
	return err
}

// RemoveHost removes host label.
func (c *CLI) RemoveHost(ctx context.Context, label string) error {
	_, err := c.run(ctx, nil, "rex", "hosts", "remove", label)
	return err
}

// Sessions returns the labels of the sessions on host.
func (c *CLI) Sessions(ctx context.Context, host string) ([]string, error) {
	var out struct {
		Sessions []struct {
			Label string `json:"label"`
		} `json:"sessions"`
	}
	if err := c.json(ctx, &out, "-S", host, "ls", "--json"); err != nil {
		return nil, err
	}
	labels := make([]string, len(out.Sessions))
	for i, s := range out.Sessions {
		labels[i] = s.Label
	}
	return labels, nil
}

// NewSession makes session name on host, its first tab a shell in dir.
func (c *CLI) NewSession(ctx context.Context, host, name, dir string) error {
	_, err := c.run(ctx, nil, "rex", "-S", host, "new", name, "-c", dir)
	return err
}

// Start runs argv in a new tab of session on host, without taking
// focus from whoever watches the session.
func (c *CLI) Start(ctx context.Context, host, session, dir, label string, argv []string) (Pane, error) {
	var out struct {
		Blocks []string `json:"block_ids"`
	}
	args := append([]string{"-S", host, "run", "-s", session, "-c", dir, "--label", label, "--focus=false", "--json", "--"}, argv...)
	if err := c.json(ctx, &out, args...); err != nil {
		return Pane{}, err
	}
	if len(out.Blocks) == 0 {
		return Pane{}, fmt.Errorf("rex run: no block in the result")
	}
	return Pane{Block: out.Blocks[0], Label: label}, nil
}

// Panes returns the terminals in session on host, each with its
// program's status.
func (c *CLI) Panes(ctx context.Context, host, session string) ([]Pane, error) {
	var out struct {
		Blocks []struct {
			ID    string `json:"block_id"`
			Label string `json:"label"`
		} `json:"blocks"`
	}
	if err := c.json(ctx, &out, "-S", host, "block", "ls", "-s", session, "--short=false", "--json"); err != nil {
		return nil, err
	}
	ps := make([]Pane, len(out.Blocks))
	for i, b := range out.Blocks {
		ps[i] = Pane{Block: b.ID, Label: b.Label}
		// A tab that closed since the listing has no status; it shows as
		// unknown rather than failing the whole list.
		var st struct {
			Records []Status `json:"records"`
		}
		if c.json(ctx, &st, "-S", host, "block", "call", "-b", b.ID, "program_status") == nil && len(st.Records) > 0 {
			ps[i].Status = st.Records[0]
		}
	}
	return ps, nil
}
