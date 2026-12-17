// Command lint runs this repository's custom go/analysis checks.
//
//	go build -o /tmp/alel-lint ./tool/lint && go vet -vettool=/tmp/alel-lint ./...
package main

import (
	"golang.org/x/tools/go/analysis/multichecker"

	"github.com/ibrhmkoz/alel/internal/lint"
)

func main() {
	multichecker.Main(lint.NoExec)
}
