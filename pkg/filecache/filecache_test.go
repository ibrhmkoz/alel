package filecache_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/filecache"
)

type note struct {
	Text  string   `json:"text"`
	Marks []string `json:"marks"`
}

func TestLoadReturnsWhatSaveWrote(t *testing.T) {
	t.Parallel()
	store := filecache.Store[note]{Dir: t.TempDir()}
	want := note{Text: "hello", Marks: []string{"a", "b"}}
	store.Save("example.com/p", want)
	got, ok := store.Load("example.com/p")
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, %v; want %+v, true", got, ok, want)
	}
}

func TestAMissingKeyIsAMiss(t *testing.T) {
	t.Parallel()
	store := filecache.Store[note]{Dir: t.TempDir()}
	got, ok := store.Load("absent")
	if ok || !reflect.DeepEqual(got, note{}) {
		t.Errorf("Load = %+v, %v; want the zero value and false", got, ok)
	}
}

func TestKeysHaveFilesOfTheirOwn(t *testing.T) {
	t.Parallel()
	store := filecache.Store[note]{Dir: t.TempDir()}
	store.Save("a/b", note{Text: "one"})
	store.Save("a_b", note{Text: "two"})
	one, _ := store.Load("a/b")
	two, _ := store.Load("a_b")
	if one.Text != "one" || two.Text != "two" {
		t.Errorf("a/b = %q, a_b = %q; want one and two", one.Text, two.Text)
	}
}

// The file name is the first 16 bytes of sha256(key) in hex. Caches written
// under it stay readable.
func TestTheFileOfAKeyKeepsItsName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	filecache.Store[note]{Dir: dir}.Save("example.com/p", note{Text: "x"})
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "af47ab6ae3371f5388dcaab5ff7c1d45.json" {
		t.Errorf("files = %v", files)
	}
}

func TestATornFileIsAMissAndTheNextSaveReplacesIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := filecache.Store[note]{Dir: dir}
	store.Save("k", note{Text: "first", Marks: []string{"a"}})
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, %v; want one", files, err)
	}
	if err := os.WriteFile(files[0], []byte(`{"text": "first", "marks": [`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Unmarshal fills the fields it read before it failed; Load must not.
	if got, ok := store.Load("k"); ok || !reflect.DeepEqual(got, note{}) {
		t.Fatalf("Load = %+v, %v; want the zero value and false", got, ok)
	}
	store.Save("k", note{Text: "second"})
	got, ok := store.Load("k")
	if !ok || got.Text != "second" {
		t.Errorf("Load = %+v, %v; want second", got, ok)
	}
}

func TestSaveLeavesNoTempFilesAndMakesTheDirectory(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "not", "made", "yet")
	store := filecache.Store[note]{Dir: dir}
	store.Save("k", note{Text: "x"})
	store.Save("k", note{Text: "y"})
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("%d files after two saves of one key, want 1", len(entries))
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("directory mode = %v, want 0700", info.Mode().Perm())
	}
}

func TestSaveInADirectoryItCannotMakeDropsTheValue(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store := filecache.Store[note]{Dir: filepath.Join(file, "sub")}
	store.Save("k", note{Text: "x"})
	if _, ok := store.Load("k"); ok {
		t.Error("a value was saved where no directory could be made")
	}
}

func TestSaveOfAValueThatIsNotJSONDropsIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := filecache.Store[func()]{Dir: dir}
	store.Save("k", func() {})
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%d files saved for a value that has no JSON", len(entries))
	}
}

func TestAStoreWithoutADirectoryMissesAndWritesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	store := filecache.Store[note]{}
	store.Save("k", note{Text: "x"})
	if _, ok := store.Load("k"); ok {
		t.Error("a store with no directory hit")
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Errorf("working directory = %v, %v; want empty", entries, err)
	}
}

// An empty directory is not the working directory.
func TestAStoreWithoutADirectoryDoesNotReadTheWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	here := filecache.Store[note]{Dir: "."}
	here.Save("k", note{Text: "x"})
	if _, ok := here.Load("k"); !ok {
		t.Fatal("setup: the value is not in the working directory")
	}
	if _, ok := (filecache.Store[note]{}).Load("k"); ok {
		t.Error("a store with no directory read the working directory")
	}
}

func TestSaveLeavesNoTempFileWhenTheRenameFails(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := filecache.Store[note]{Dir: dir}
	store.Save("k", note{Text: "x"})
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, %v; want one", files, err)
	}
	// A directory where the file goes cannot be replaced by a rename.
	if err := os.Remove(files[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(files[0], 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(files[0], "in"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store.Save("k", note{Text: "y"})
	left, err := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}
