package command_test

import (
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/command"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

func TestExecReturnsStdout(t *testing.T) {
	out, err := command.Exec(t.Context(), strings.NewReader("hi"), "sh", "-c", "cat; echo ' there'; echo noise >&2")
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, string(out), "hi there\n")
}

func TestExecGivesAnEmptyStdinByDefault(t *testing.T) {
	out, err := command.Exec(t.Context(), nil, "sh", "-c", "wc -c")
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, strings.TrimSpace(string(out)), "0")
}

func TestExecFailureCarriesStderr(t *testing.T) {
	_, err := command.Exec(t.Context(), nil, "sh", "-c", "echo 'no such VM' >&2; exit 3")

	assert.EqualText(t, err.Error(), "sh -c echo 'no such VM' >&2; exit 3: exit status 3: no such VM")
}

func TestExecFailureWithoutStderr(t *testing.T) {
	_, err := command.Exec(t.Context(), nil, "sh", "-c", "exit 1")

	assert.EqualText(t, err.Error(), "sh -c exit 1: exit status 1")
}
