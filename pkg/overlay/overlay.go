// Package overlay writes the files that go build -overlay reads, so a test
// binary can be built with some files of a package replaced and the files
// on disk left alone.
package overlay

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Write puts each replacement in work, under the base name of the file it
// replaces, and writes work/overlay.json to name them. It returns the path
// of that json, which is what gotest.Build takes. The key of replace is the
// absolute path of the file to replace; it need not exist, so a file can be
// added too.
//
// Two replacements may not share a base name, and none may be named
// overlay.json: the files would overwrite each other in work. Write
// returns an error for them before it writes anything.
//
// Write may be called again with the same work: it overwrites what an
// earlier call left, a half-written one included.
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
		return "", err //alel:ignore as above
	}
	file := filepath.Join(work, "overlay.json")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return "", err
	}
	return file, nil
}
