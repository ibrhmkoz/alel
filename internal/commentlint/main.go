// Command commentlint checks the shape of Go comments against ADR-0017.
//
//	go run ./internal/commentlint [-all] [dir ...]
//
// It prints file:line: [check] message for each finding and exits 1 if
// there is one. With no dir it walks the current directory. -all also
// checks the directories that the allowlist skips.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	roots := os.Args[1:]
	all := len(roots) > 0 && roots[0] == "-all"
	if all {
		roots = roots[1:]
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}
	failed := false
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := entry.Name()
			if entry.IsDir() {
				if name == "testdata" || (strings.HasPrefix(name, ".") && path != root) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".go") || (!all && notYetChecked(filepath.ToSlash(filepath.Dir(path)))) {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			findings, err := Check(filepath.ToSlash(path), src)
			if err != nil {
				return err
			}
			for _, finding := range findings {
				fmt.Println(finding)
				failed = true
			}
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if failed {
		os.Exit(1)
	}
}
