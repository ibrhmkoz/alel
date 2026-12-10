// Command measurements opens docs/measurements.py, the measurements
// notebook, in marimo.
//
//	go run ./tool/measurements
//
// It needs uv. uv runs the notebook with the Python from mise.toml.
package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/ibrhmkoz/alel/pkg/command"
)

func main() {
	cmd := exec.Command("uv", "run", "marimo", "run", "docs/measurements.py")
	cmd.Stdin = os.Stdin
	if err := command.Show(os.Stdout, cmd); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
