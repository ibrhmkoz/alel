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

func TestReadOfAHomePathWithATilde(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("answer.md", []byte("home\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := read(context.Background(), "~/answer.md", "sh", "-c")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, got, "home\n")
}

func TestReadFailureTextHasNoDanglingColon(t *testing.T) {
	_, err := read(context.Background(), "/tmp/a.md", "sh", "-c", "exit 255")
	assert.EqualText(t, fmt.Sprint(err), "read /tmp/a.md: exit status 255")
	_, err = read(context.Background(), "/tmp/a.md", "sh", "-c", "echo no route >&2; exit 255")
	assert.EqualText(t, fmt.Sprint(err), "read /tmp/a.md: exit status 255: no route")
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
