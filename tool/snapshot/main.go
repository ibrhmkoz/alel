// Command snapshot builds the release archives and the Homebrew cask into
// dist/. It publishes nothing.
//
//	go run ./tool/snapshot
package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/ibrhmkoz/alel/pkg/command"
)

func main() {
	cmd := exec.Command("goreleaser", "release", "--snapshot", "--clean")
	cmd.Stdin = os.Stdin
	if err := command.Show(os.Stdout, cmd); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
