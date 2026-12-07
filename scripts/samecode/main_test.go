package main

import (
	"strings"
	"testing"
)

func TestSame(t *testing.T) {
	t.Parallel()
	const before = `package p

// F does a thing.
func F() int {
	return 1 // one
}

//alel:ignore the old reason
var x = F()

//go:noinline
func G() {}
`
	tests := []struct {
		name, after, wantErr string
	}{
		{"ignore moved", "package p\n\nfunc F() int {\n\treturn 1\n}\n\nvar x = F() //alel:ignore\n\n//go:noinline\nfunc G() {}\n", "directives changed"},
		{"ignore reason shortened", strings.Replace(before, "the old reason", "short", 1), ""},
		{"ignore reason dropped", strings.Replace(before, " the old reason", "", 1), ""},
		{"comments rewritten", strings.ReplaceAll(strings.ReplaceAll(before, "does a thing", "does it"), "// one", "// 1"), ""},
		{"code changed", strings.Replace(before, "return 1", "return 2", 1), "code changed"},
		{"directive dropped", strings.Replace(before, "//go:noinline\n", "", 1), "directives changed"},
		{"ignore dropped", strings.Replace(before, "//alel:ignore the old reason\n", "", 1), "directives changed"},
		{"after does not scan", "package p\nvar s = \"open\n", "string literal not terminated"},
		{"blank lines and comments gone", "package p\nfunc F() int {\nreturn 1\n}\n//alel:ignore\nvar x = F()\n//go:noinline\nfunc G() {}\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := Same([]byte(before), []byte(tt.after))
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("got error %v, want none", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("got %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestSameRejectsUnscannableBefore(t *testing.T) {
	t.Parallel()
	err := Same([]byte("package p\nvar s = \"open\n"), []byte("package p\n"))
	if err == nil || !strings.Contains(err.Error(), "string literal not terminated") {
		t.Fatalf("got %v, want a scan error", err)
	}
}
