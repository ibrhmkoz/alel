package mutate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

func out(names ...string) []byte {
	var b strings.Builder
	for _, n := range names {
		verdict := "PASS"
		if after, ok := strings.CutPrefix(n, "!"); ok {
			n, verdict = after, "FAIL"
		}
		fmt.Fprintf(&b, "\x16--- %s: %s (0.00s)\n", verdict, n)
	}
	return []byte(b.String())
}

func TestTopFailed(t *testing.T) {
	g := topGroup{name: "TestA", leaves: []killmatrix.Test{{Name: "TestA/x"}, {Name: "TestA/y"}}}
	for _, c := range []struct {
		out  []byte
		want bool
	}{
		{out("TestA/x", "TestA/y", "TestA"), false},
		{out("TestA/x", "!TestA/y"), true},
		{out("!TestA"), true},
		{out("TestB", "!TestC"), false},
		{nil, false},
	} {
		if got := topFailed(g, gotest.Parse(c.out, false, false)); got != c.want {
			t.Errorf("%q: topFailed %v, want %v", c.out, got, c.want)
		}
	}
}
