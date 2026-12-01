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

func TestRunDropsStdout(t *testing.T) {
	if err := command.Run(t.Context(), "sh", "-c", "echo ignored"); err != nil {
		t.Fatal(err)
	}

	err := command.Run(t.Context(), "sh", "-c", "echo 'no such VM' >&2; exit 3")

	assert.EqualText(t, err.Error(), "sh -c echo 'no such VM' >&2; exit 3: exit status 3: no such VM")
}

func TestDecodeReadsJSONFromStdout(t *testing.T) {
	var out struct {
		Name string `json:"name"`
	}

	if err := command.Decode(t.Context(), &out, "sh", "-c", `echo '{"name": "feat-a", "status": "running"}'`); err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, out.Name, "feat-a")
}

func TestDecodeNamesTheProgramWhoseOutputIsNotJSON(t *testing.T) {
	var out struct{}

	err := command.Decode(t.Context(), &out, "sh", "-c", "echo Sign in at https://boxd.sh")

	assert.EqualText(t, err.Error(), "sh -c echo Sign in at https://boxd.sh: output is not JSON: invalid character 'S' looking for beginning of value")
}

func TestDecodePassesOnTheProgramsFailure(t *testing.T) {
	var out struct{}

	err := command.Decode(t.Context(), &out, "sh", "-c", "exit 1")

	assert.EqualText(t, err.Error(), "sh -c exit 1: exit status 1")
}
