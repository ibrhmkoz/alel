package petek

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/boxd"
)

func TestSentTimeRoundTrips(t *testing.T) {
	at := time.Date(2026, 12, 5, 9, 30, 15, 123456789, time.UTC)
	assert.EqualText(t, formatSent(at), "2026-12-05T09:30:15.123456789Z\n")
	assert.EqualText(t, parseSent(formatSent(at)).String(), at.String())
}

// Nothing sent, or a file we can't read, means no send: Wait then takes
// any report that is not working.
func TestNoSentTimeIsTheZeroTime(t *testing.T) {
	assert.EqualText(t, parseSent("").String(), time.Time{}.String())
	assert.EqualText(t, parseSent("garbage\n").String(), time.Time{}.String())
	assert.EqualText(t, formatSent(time.Time{}), "0001-01-01T00:00:00Z\n")
}

func TestSentFileIsPerTab(t *testing.T) {
	assert.EqualText(t, sentFile("claude-2"), ".petek/sent/claude-2")
}

// A drop makes the call fail. Ride keeps trying while the VM and the
// tab are still there.
func TestRideKeepsTryingThroughDrops(t *testing.T) {
	calls := 0
	got, err := ride(t.Context(), func(context.Context) (string, error) {
		calls++
		if calls < 3 {
			return "", errors.New("ssh tunnel failed")
		}
		return "done", nil
	}, func(context.Context) error { return nil }, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprintf("%s after %d calls", got, calls), "done after 3 calls")
}

// A tab that is closed, or a VM that is removed or stopped, is no drop.
func TestRideStopsWhenTheTabIsGone(t *testing.T) {
	calls := 0
	_, err := ride(t.Context(), func(context.Context) (string, error) {
		calls++
		return "", errors.New("ssh tunnel failed")
	}, func(context.Context) error { return fmt.Errorf("%w: a is %w", ErrNoTab, ErrStopped) }, time.Millisecond)
	if !errors.Is(err, ErrNoTab) || !errors.Is(err, ErrStopped) {
		t.Errorf("err = %v, want ErrNoTab and ErrStopped", err)
	}
	assert.EqualText(t, fmt.Sprint(calls), "1")
}

// The caller's deadline ends the riding. The error says why.
func TestRideEndsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := ride(ctx, func(context.Context) (string, error) {
		return "", errors.New("ssh tunnel failed")
	}, func(context.Context) error { return nil }, time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
}

// scene is what checkTab finds, and the calls it made, in order.
type scene struct {
	machines  []boxd.Info
	listErr   error
	healErr   error
	exists    bool
	existsErr error
	calls     []string
}

func (s *scene) check() error {
	return checkTab(t0, "feat-a", "claude", func(context.Context) ([]boxd.Info, error) {
		s.calls = append(s.calls, "list")
		return s.machines, s.listErr
	}, func(context.Context) error {
		s.calls = append(s.calls, "heal")
		return s.healErr
	}, func(context.Context) (bool, error) {
		s.calls = append(s.calls, "exists")
		return s.exists, s.existsErr
	})
}

var t0 = context.Background()

func TestCheckTabHealsTheHostBeforeLookingForTheBlock(t *testing.T) {
	s := &scene{machines: []boxd.Info{{Name: "feat-a", Status: "running"}}, exists: true}
	if err := s.check(); err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, strings.Join(s.calls, ","), "list,heal,exists")
}

func TestCheckTabSaysWhenTheTabIsGone(t *testing.T) {
	running := []boxd.Info{{Name: "feat-a", Status: "running"}}

	s := &scene{machines: nil}
	assert.EqualText(t, fmt.Sprint(s.check()), "no tab: VM feat-a is gone")
	assert.EqualText(t, strings.Join(s.calls, ","), "list")

	s = &scene{machines: []boxd.Info{{Name: "feat-a", Status: "stopped"}}}
	err := s.check()
	if !errors.Is(err, ErrNoTab) || !errors.Is(err, ErrStopped) {
		t.Errorf("stopped VM: %v, want ErrNoTab and ErrStopped", err)
	}

	// The block is not there, though another tab may have its label.
	s = &scene{machines: running, exists: false}
	err = s.check()
	if !errors.Is(err, ErrNoTab) {
		t.Errorf("closed tab: %v, want ErrNoTab", err)
	}
	assert.EqualText(t, fmt.Sprint(err), `no tab: feat-a has no tab "claude"`)
}

// What can't be asked is not an answer: ride tries again.
func TestCheckTabIsSilentWhenItCannotTell(t *testing.T) {
	running := []boxd.Info{{Name: "feat-a", Status: "running"}}

	s := &scene{listErr: errors.New("boxd unreachable")}
	if err := s.check(); err != nil {
		t.Errorf("list failed: %v, want nil", err)
	}
	assert.EqualText(t, strings.Join(s.calls, ","), "list")

	s = &scene{machines: running, healErr: errors.New("rex hosts failed")}
	if err := s.check(); err != nil {
		t.Errorf("heal failed: %v, want nil", err)
	}
	assert.EqualText(t, strings.Join(s.calls, ","), "list,heal")

	s = &scene{machines: running, existsErr: errors.New("ssh tunnel failed")}
	if err := s.check(); err != nil {
		t.Errorf("exists failed: %v, want nil", err)
	}
}

// A VM that boxd lists but ssh can't reach yet is booting. The lookup
// waits for it.
func TestLookWaitsForABootingVM(t *testing.T) {
	list := func(context.Context) ([]boxd.Info, error) {
		return []boxd.Info{{Name: "feat-a", Status: "running"}}, nil
	}
	calls := 0
	got, err := rideVM(t.Context(), "feat-a", func(context.Context) (string, error) {
		calls++
		if calls < 3 {
			return "", errors.New("ssh: Could not resolve hostname feat-a.boxd")
		}
		return "tabs", nil
	}, list, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprintf("%s after %d calls", got, calls), "tabs after 3 calls")
}

// A VM that is gone or stopped has no tab, now. It is no boot.
func TestLookStopsWhenTheVMIsGoneOrStopped(t *testing.T) {
	calls := 0
	try := func(context.Context) (string, error) {
		calls++
		return "", errors.New("ssh: Could not resolve hostname feat-a.boxd")
	}

	_, err := rideVM(t.Context(), "feat-a", try, func(context.Context) ([]boxd.Info, error) {
		return nil, nil
	}, time.Millisecond)
	assert.EqualText(t, fmt.Sprint(err), "no tab: VM feat-a is gone")

	_, err = rideVM(t.Context(), "feat-a", try, func(context.Context) ([]boxd.Info, error) {
		return []boxd.Info{{Name: "feat-a", Status: "stopped"}}, nil
	}, time.Millisecond)
	if !errors.Is(err, ErrNoTab) || !errors.Is(err, ErrStopped) {
		t.Errorf("stopped VM: %v, want ErrNoTab and ErrStopped", err)
	}
	assert.EqualText(t, fmt.Sprint(calls), "2")
}

// When boxd can't say either, the lookup keeps trying.
func TestLookKeepsTryingWhenBoxdCannotTell(t *testing.T) {
	calls := 0
	got, err := rideVM(t.Context(), "feat-a", func(context.Context) (string, error) {
		calls++
		if calls < 2 {
			return "", errors.New("ssh tunnel failed")
		}
		return "tabs", nil
	}, func(context.Context) ([]boxd.Info, error) {
		return nil, errors.New("boxd unreachable")
	}, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, got, "tabs")
}
