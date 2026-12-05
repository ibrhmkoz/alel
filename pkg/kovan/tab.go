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
// the VM's only agent: its one tab that is not the shell. A stopped VM's
// error says how to start it.
func FindTab(ctx context.Context, name, label string) (*petek.Tab, error) {
	if label == "" {
		tabs, err := petek.Tabs(ctx, name)
		if err != nil {
			return nil, hint(name, err)
		}
		if label, err = onlyAgent(name, tabs); err != nil {
			return nil, err
		}
	}
	tab, err := petek.FindTab(ctx, name, label)
	if err != nil {
		return nil, hint(name, err)
	}
	return tab, nil
}

func hint(name string, err error) error {
	if errors.Is(err, petek.ErrStopped) {
		return fmt.Errorf("%w: kovan up %s", err, name)
	}
	return err
}

// shellTab is the tab every VM's session starts with.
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
