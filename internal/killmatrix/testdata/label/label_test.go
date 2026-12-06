package label

import "testing"

func TestName(t *testing.T) {
	if got := Name("ada"); got != "ada" {
		t.Fatalf("got %q, want ada", got)
	}
}
