// Command snapshot builds the release archives and the Homebrew cask into
// dist/. It publishes nothing.
//
//	go run ./tool/snapshot
package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	cmd := exec.Command("goreleaser", "release", "--snapshot", "--clean")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "snapshot:", err)
		os.Exit(1)
	}
}
