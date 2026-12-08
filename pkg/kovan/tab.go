package kovan

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// FindTab returns the tab labeled label on VM name. An empty label means
// the VM's only agent, its one tab that is not the shell.
func FindTab(ctx context.Context, name, label string) (*petek.Tab, error) {
	if label != "" {
		tab, err := petek.FindTab(ctx, name, label)
		return tab, hint(name, err)
	}
	tab, err := petek.FindTabFunc(ctx, name, func(tabs []rex.BlockInfo) (string, error) {
		return onlyAgent(name, tabs)
	})
	return tab, hint(name, err)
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
