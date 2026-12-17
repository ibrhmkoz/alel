// Command ignores harvests //alel:ignore comments from a Go module and groups
// unique ignore sites by operator, AST node and type shape.
//
//	go run ./tool/ignores
//	go run ./tool/ignores -dir ../other-repo ./...
//	go run ./tool/ignores -json ./...
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/ibrhmkoz/alel/internal/alel"
	"github.com/ibrhmkoz/alel/pkg/ignores"
)

func main() {
	dir := flag.String("dir", ".", "module directory to scan")
	asJSON := flag.Bool("json", false, "print one JSON object per ignored site")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	report, err := ignores.Harvest(ctx, *dir, alel.IgnoreDirective, flag.Args()...)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ignores:", err)
		os.Exit(1)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		for _, site := range report.Sites {
			if err := enc.Encode(site); err != nil {
				fmt.Fprintln(os.Stderr, "ignores:", err)
				os.Exit(1)
			}
		}
		return
	}
	fmt.Print(report)
}
