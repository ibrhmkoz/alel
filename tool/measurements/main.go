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
)

func main() {
	cmd := exec.Command("uv", "run", "marimo", "run", "docs/measurements.py")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "measurements:", err)
		os.Exit(1)
	}
}
