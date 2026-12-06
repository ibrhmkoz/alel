package readfile

import "testing"

func TestReadWorks(t *testing.T) {
	if _, err := Read("readfile.go"); err != nil {
		t.Fatal(err)
	}
}
