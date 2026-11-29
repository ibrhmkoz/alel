package mutant_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/mutant"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

func TestReadableDropsRepairClosures(t *testing.T) {
	src := `package p

import "errors"

var errBad = errors.New("bad")

func f(n int) error {
	derr := errBad
	if derr != nil {
		return errBad
	}
	a, b := n, n
	if a > b {
		return nil
	}
	return nil
}

func g() error {
	e := errBad
	return e
}
`
	var b strings.Builder
	for _, m := range find(t, "r.go", src) {
		if m.Repaired && m.Operator != mutant.SDL {
			fmt.Fprintf(&b, "%s\n  => %s\n", m.Mutated, mutant.Readable(m.Mutated))
		}
	}
	assert.EqualText(t, b.String(), `
		func() bool { _ = derr; return true }()
		  => true
		func() bool { _ = derr; return false }()
		  => false
		func() bool { _, _ = a, b; return true }()
		  => true
		func() bool { _, _ = a, b; return false }()
		  => false
		return func() error { _ = e; return nil }()
		  => return nil
	`)
}

func TestReadableLeavesOtherTextAlone(t *testing.T) {
	for _, s := range []string{
		"x >= 0",
		"func() bool { return true }()",
		"(deleted)",
		"_ = derr",
	} {
		assert.EqualText(t, mutant.Readable(s), s)
	}
}
