package schemata_test

import (
	"go/importer"
	"go/types"
	"sync"

	"golang.org/x/tools/go/packages"
)

// stdImporter caches standard library packages across tests so each test
// does not re-read export data from disk.
var stdImporter = &cachedImporter{base: importer.Default(), cache: map[string]*types.Package{}}

type cachedImporter struct {
	mu    sync.Mutex
	base  types.Importer
	cache map[string]*types.Package
}

func (c *cachedImporter) Import(path string) (*types.Package, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pkg, ok := c.cache[path]; ok {
		return pkg, nil
	}
	pkg, err := c.base.Import(path)
	if err == nil {
		c.cache[path] = pkg
	}
	return pkg, err
}

// loadStdlib loads the stdlib packages TestEmbedTypeChecks needs in one
// packages.Load call.
var loadStdlib = sync.OnceValues(func() ([]*packages.Package, error) {
	cfg := &packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps}
	return packages.Load(cfg, "cmp", "os", "strconv", "sort", "strings", "net/url", "encoding/csv", "text/tabwriter", "path", "bufio")
})
