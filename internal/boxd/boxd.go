// Package boxd drives the boxd CLI's machines: list, create from a
// snapshot, and remove.
package boxd

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ibrhmkoz/allele/internal/command"
)

// Machine is a boxd VM.
type Machine struct {
	Name   string `json:"name"`
	Status string `json:"status"` // running, stopped, ...
	TTL    string `json:"ttl"`    // time left until boxd deletes it, as "6d 23h"
}

// CLI runs boxd commands through run.
type CLI struct {
	run command.Runner
}

// New returns a CLI that runs the boxd on PATH, or through run if not nil.
func New(run command.Runner) *CLI {
	if run == nil {
		run = command.Exec
	}
	return &CLI{run: run}
}

// List returns the org's machines.
func (c *CLI) List(ctx context.Context) ([]Machine, error) {
	out, err := c.run(ctx, nil, "boxd", "machine", "list", "--json")
	if err != nil {
		return nil, err
	}
	var ms []Machine
	if err := json.Unmarshal(out, &ms); err != nil {
		return nil, fmt.Errorf("boxd machine list: %w", err)
	}
	return ms, nil
}

// Create makes machine name from snapshot; boxd deletes it ttl later.
func (c *CLI) Create(ctx context.Context, name, snapshot, ttl string) error {
	_, err := c.run(ctx, nil, "boxd", "machine", "new", name, "--from-snapshot", snapshot, "--delete-after", ttl)
	return err
}

// Remove deletes machine name.
func (c *CLI) Remove(ctx context.Context, name string) error {
	_, err := c.run(ctx, nil, "boxd", "machine", "rm", "-y", name)
	return err
}
