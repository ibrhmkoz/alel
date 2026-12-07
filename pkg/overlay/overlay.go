// Package overlay writes the files that go build -overlay reads.
// A test binary can then build with some files replaced and none on disk
// touched.
package overlay

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Write puts each replacement in work under the base name of the file it
// replaces. It writes work/overlay.json and returns its path.
// The keys of replace are absolute paths. A key need not exist on disk.
//
// Two replacements may not share a base name, and none may be named
// overlay.json. They would overwrite each other in work.
// Write returns an error for them before it writes anything.
//
// Write may run again with the same work. It overwrites what an earlier
// call left, even a half-written one.
func Write(work string, replace map[string][]byte) (string, error) {
	taken := map[string]string{"overlay.json": "the overlay itself"}
	for original := range replace {
		name := filepath.Base(original)
		if other, ok := taken[name]; ok {
			return "", fmt.Errorf("overlay: %s would overwrite %s in %s", original, other, work)
		}
		taken[name] = original
	}
	if err := os.MkdirAll(work, 0o700); err != nil {
		return "", err
	}
	paths := map[string]string{}
	for original, text := range replace {
		path := filepath.Join(work, filepath.Base(original))
		if err := os.WriteFile(path, text, 0o600); err != nil {
			return "", err
		}
		paths[original] = path
	}
	data, err := json.Marshal(map[string]map[string]string{"Replace": paths})
	if err != nil { //alel:ignore Marshal of a map of strings cannot fail
		return "", err //alel:ignore
	}
	file := filepath.Join(work, "overlay.json")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return "", err
	}
	return file, nil
}
