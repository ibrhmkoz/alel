package boxd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestReadLineEndsOptionsBeforeTheFile(t *testing.T) {
	assert.EqualText(t, readLine(".petek/sent/claude"),
		`test -e './.petek/sent/claude' || exit 66; cat -- './.petek/sent/claude'`)
	assert.EqualText(t, readLine("/tmp/it's.md"),
		`test -e '/tmp/it'\''s.md' || exit 66; cat -- '/tmp/it'\''s.md'`)
}

// These run the read line in a local sh, as ssh runs it on the VM.

func TestReadReturnsTheContent(t *testing.T) {
	file := filepath.Join(t.TempDir(), "answer.md")
	if err := os.WriteFile(file, []byte("PONG\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := read(context.Background(), file, "sh", "-c")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, got, "PONG\n")
}

func TestReadOfAMissingFileIsErrNotExist(t *testing.T) {
	_, err := read(context.Background(), "/nonexistent/answer.md", "sh", "-c")
	assert.EqualText(t, fmt.Sprint(err), "read /nonexistent/answer.md: file does not exist")
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%v is not ErrNotExist", err)
	}
}

func TestReadOfADirectoryIsTheRemoteAnswer(t *testing.T) {
	dir := t.TempDir()
	_, err := read(context.Background(), dir, "sh", "-c")
	pathErr, ok := errors.AsType[*fs.PathError](err)
	if !ok {
		t.Fatalf("%v is not a PathError", err)
	}
	if errors.Is(err, os.ErrNotExist) {
		t.Errorf("%v is ErrNotExist", err)
	}
	assert.EqualText(t, pathErr.Path, dir)
}

func TestReadOfAnUnreadableFileIsTheRemoteAnswer(t *testing.T) {
	file := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(file, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(file); err == nil {
		t.Skip("this user reads any file")
	}
	_, err := read(context.Background(), file, "sh", "-c")
	if _, ok := errors.AsType[*fs.PathError](err); !ok {
		t.Fatalf("%v is not a PathError", err)
	}
}

func TestReadOfAFileNamedLikeAnOption(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"-", "-n"} {
		if err := os.WriteFile(name, []byte("dash\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := read(context.Background(), name, "sh", "-c")
		if err != nil {
			t.Fatal(err)
		}
		assert.EqualText(t, got, "dash\n")
	}
}

func TestReadWhenSSHFailsIsNotTheRemoteAnswer(t *testing.T) {
	_, err := read(context.Background(), "/tmp/a.md", "sh", "-c", "echo no route >&2; exit 255")
	if IsAnswer(err) || errors.Is(err, os.ErrNotExist) {
		t.Errorf("%v is a remote answer", err)
	}
	if err == nil {
		t.Error("no error")
	}
}

func TestIsAnswerTellsRemoteAnswersFromSSHFailures(t *testing.T) {
	_, missing := read(context.Background(), "/nonexistent/a.md", "sh", "-c")
	_, dropped := read(context.Background(), "/tmp/a.md", "sh", "-c", "exit 255")
	if !IsAnswer(missing) || IsAnswer(dropped) || IsAnswer(nil) {
		t.Errorf("IsAnswer: missing %v, dropped %v, nil %v", IsAnswer(missing), IsAnswer(dropped), IsAnswer(nil))
	}
}
