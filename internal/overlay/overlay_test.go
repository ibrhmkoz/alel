package overlay_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ibrhmkoz/alel/internal/overlay"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

func TestWritePutsEachReplacementInWorkAndNamesItInTheOverlay(t *testing.T) {
	t.Parallel()
	work := filepath.Join(t.TempDir(), "work")
	file, err := overlay.Write(work, map[string][]byte{
		"/repo/p/a.go":     []byte("package p // a\n"),
		"/repo/p/new.go":   []byte("package p // new\n"),
		"/repo/other/b.go": []byte("package q // b\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(work, "overlay.json"); file != want {
		t.Errorf("overlay file = %q, want %q", file, want)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ Replace map[string]string }
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"/repo/p/a.go":     filepath.Join(work, "a.go"),
		"/repo/p/new.go":   filepath.Join(work, "new.go"),
		"/repo/other/b.go": filepath.Join(work, "b.go"),
	}
	if !reflect.DeepEqual(got.Replace, want) {
		t.Errorf("Replace = %v, want %v", got.Replace, want)
	}
	text, err := os.ReadFile(filepath.Join(work, "a.go"))
	if err != nil || string(text) != "package p // a\n" {
		t.Errorf("a.go = %q, %v", text, err)
	}
}

// Writing again, with other files, leaves the overlay as the last call said:
// a half-written work directory from an earlier try does not matter.
func TestWriteAgainReplacesTheOverlay(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	if _, err := overlay.Write(work, map[string][]byte{"/repo/a.go": []byte("one")}); err != nil {
		t.Fatal(err)
	}
	file, err := overlay.Write(work, map[string][]byte{"/repo/b.go": []byte("two")})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ Replace map[string]string }
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"/repo/b.go": filepath.Join(work, "b.go")}; !reflect.DeepEqual(got.Replace, want) {
		t.Errorf("Replace = %v, want %v", got.Replace, want)
	}
}

func TestWriteFailsWhenWorkIsAFile(t *testing.T) {
	t.Parallel()
	work := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(work, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := overlay.Write(work, map[string][]byte{"/repo/a.go": nil}); err == nil {
		t.Error("no error writing into a file")
	}
}

func TestWriteFailsWhenAReplacementCannotBeWritten(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	if err := os.Mkdir(filepath.Join(work, "a.go"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := overlay.Write(work, map[string][]byte{"/repo/a.go": []byte("x")}); err == nil {
		t.Error("no error writing over a directory")
	}
}

func TestWriteFailsWhenTheOverlayCannotBeWritten(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	if err := os.Mkdir(filepath.Join(work, "overlay.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := overlay.Write(work, map[string][]byte{"/repo/a.go": []byte("x")}); err == nil {
		t.Error("no error writing the overlay over a directory")
	}
}

// go build reads the overlay: the test binary built with it runs the
// replacement, not the file on disk.
func TestGoBuildRunsTheReplacement(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":    "module example.com/p\n\ngo 1.21\n",
		"p.go":      "package p\n\nfunc F() int { return 1 }\n",
		"p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {\n\tif F() != 1 {\n\t\tt.Fatal(\"F is not 1\")\n\t}\n}\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	plain := filepath.Join(t.TempDir(), "plain.test")
	if out, err := gotest.Build(t.Context(), dir, plain, ""); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	if report := gotest.Run(t.Context(), plain, gotest.Options{Dir: dir, Tests: []string{"TestF"}}); !report.OK {
		t.Fatal("the test fails without the overlay")
	}
	work := t.TempDir()
	file, err := overlay.Write(work, map[string][]byte{filepath.Join(dir, "p.go"): []byte("package p\n\nfunc F() int { return 2 }\n")})
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(work, "p.test")
	if out, err := gotest.Build(t.Context(), dir, bin, file); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	if report := gotest.Run(t.Context(), bin, gotest.Options{Dir: dir, Tests: []string{"TestF"}}); report.OK {
		t.Error("the test passes: the overlay was not used")
	}
}
