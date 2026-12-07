// Package filecache keeps JSON values on disk, one file per key.
//
// A key may be any string, such as an import path. A hash names its file.
// A write goes to a temp file and is renamed into place. A reader never
// sees half a value.
//
// Saving is best effort. A cache that cannot write costs time, not answers.
// A missing, unreadable or torn file is a miss. The next Save replaces it.
//
// The zero Store has no directory. It misses every Load, saves nothing and
// never reads the working directory.
package filecache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

type Store[T any] struct {
	Dir string
}

func (s Store[T]) path(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(s.Dir, hex.EncodeToString(sum[:16])+".json")
}

// Load returns the value saved under key. It reports false, and returns the
// zero value, when there is none or the file cannot be read as a T.
func (s Store[T]) Load(key string) (T, bool) {
	var zero T
	if s.Dir == "" {
		return zero, false
	}
	// A file that cannot be read gives no data, and no data is not JSON.
	data, _ := os.ReadFile(s.path(key))
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return zero, false
	}
	return value, true
}

// Save writes value under key, replacing any earlier one. It makes Dir if
// it is missing. A failure drops the value.
func (s Store[T]) Save(key string, value T) {
	if s.Dir == "" { //alel:ignore < is the same: MkdirAll of no directory fails below
		return
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil { //alel:ignore
		return
	}
	data, err := json.Marshal(value)
	if err != nil { //alel:ignore
		return
	}
	tmp, err := os.CreateTemp(s.Dir, "cache-*.tmp")
	if err != nil { //alel:ignore
		return
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil { //alel:ignore
		_ = os.Remove(name) //alel:ignore
		return
	}
	if err := os.Rename(name, s.path(key)); err != nil {
		_ = os.Remove(name)
	}
}
