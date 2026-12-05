package petek

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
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
