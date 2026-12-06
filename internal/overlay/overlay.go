// Package overlay writes the files that go build -overlay reads, so a test
// binary can be built with some files of a package replaced and the files
// on disk left alone.
package overlay

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Write puts each replacement in work, under the base name of the file it
// replaces, and writes work/overlay.json to name them. It returns the path
// of that json, which is what gotest.Build takes. The key of replace is the
// absolute path of the file to replace; it need not exist, so a file can be
// added too.
//
// Write may be called again with the same work: it overwrites what an
// earlier call left, a half-written one included.
func Write(work string, replace map[string][]byte) (string, error) {
	if err := os.MkdirAll(work, 0o700); err != nil { //alel:ignore without it the first WriteFile fails for the same reason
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
