// Package rex drives Rex, the terminal multiplexer, through the rex CLI
// on PATH, and talks to the programs in its blocks as a person at the
// keyboard does.
//
// A [Server] is a running Rex daemon: [Local] is the one on this
// machine, [Remote] the one on a remote machine. The hierarchy is
// [Server] → [Session] → [Block]: a server holds sessions, a session
// holds blocks, and a block is a terminal with a program in it.
//
// A host is not a Server but a record: a label and how to reach a
// remote machine, such as ssh://devbox. Rex keeps hosts in your home,
// so every device that follows it sees them. [EnsureHost] makes one; then
// rex -S label, the Rex app's Switch Host, and [Remote] reach the
// daemon on that machine.
//
//	s, err := rex.Local().NewSession(ctx, "build", "/src/app")
//	b, err := s.Run(ctx, "claude", "/src/app", "claude", "--", "fix the build")
//	err = b.Send(ctx, "now run the tests")
//
// Run and Send block until the program ends its turn: until it reports,
// by Rex's Program Status Protocol (OSC 7501), any state but working.
// Ending ctx stops the waiting, not the program, which runs on in Rex.
package rex

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ibrhmkoz/alel/pkg/command"
)

// Hosts returns the labels of your hosts.
func Hosts(ctx context.Context) ([]string, error) {
	var out struct {
		Hosts []struct {
			Host struct {
				Label string `json:"label"`
			} `json:"host"`
		} `json:"hosts"`
	}
	if err := command.Decode(ctx, &out, "rex", "hosts", "list", "--json"); err != nil {
		return nil, err
	}
	labels := make([]string, len(out.Hosts))
	for i, h := range out.Hosts {
		labels[i] = h.Host.Label
	}
	return labels, nil
}

// EnsureHost adds host label pointing to endpoint (such as ssh://devbox).
// If label already exists, it does nothing and keeps the existing endpoint.
func EnsureHost(ctx context.Context, label, endpoint string) error {
	ok, err := hasHost(ctx, label)
	if err != nil || ok {
		return err
	}
	return command.Run(ctx, "rex", "hosts", "add", label, endpoint)
}

// RemoveHost deletes the record of host label. A host already gone is
// no error.
func RemoveHost(ctx context.Context, label string) error {
	ok, err := hasHost(ctx, label)
	if err != nil || !ok {
		return err
	}
	return command.Run(ctx, "rex", "hosts", "remove", label)
}

// hasHost reports whether a host of label exists. Rex compares host
// labels ignoring case, so hasHost does too.
func hasHost(ctx context.Context, label string) (bool, error) {
	hosts, err := Hosts(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, label) }), nil
}

// Server is a running Rex daemon, the one that holds sessions: on this
// machine ([Local]) or on a remote host ([Remote]).
type Server struct {
	host string // a host's label; empty for this machine
}

// Local is the Rex daemon on this machine.
func Local() *Server { return &Server{} }

// Remote is the Rex daemon on the remote host with label, as rex -S label
// reaches it. The host must be recorded first; see [EnsureHost].
func Remote(label string) *Server { return &Server{host: label} }

func (s *Server) argv(args ...string) []string {
	if s.host == "" {
		return append([]string{"rex"}, args...)
	}
	return append([]string{"rex", "-S", s.host}, args...)
}

// SessionFilter picks sessions by what they were made with. Zero fields
// match any session.
type SessionFilter struct {
	Label string // exact; labels need not be unique, so several may match
}

// Sessions returns the server's sessions that filter matches.
func (s *Server) Sessions(ctx context.Context, filter SessionFilter) ([]*Session, error) {
	var out struct {
		Sessions []struct {
			ID    string `json:"session_id"`
			Label string `json:"label"`
		} `json:"sessions"`
	}
	if err := command.Decode(ctx, &out, s.argv("ls", "--json")...); err != nil {
		return nil, err
	}
	var sessions []*Session
	for _, o := range out.Sessions {
		if filter.Label != "" && o.Label != filter.Label {
			continue
		}
		sessions = append(sessions, &Session{server: s, id: o.ID, label: o.Label})
	}
	return sessions, nil
}

// NewSession makes session label, its first block a shell in dir.
func (s *Server) NewSession(ctx context.Context, label, dir string) (*Session, error) {
	var out struct {
		ID string `json:"session_id"`
	}
	if err := command.Decode(ctx, &out, s.argv("new", label, "-c", dir, "--json")...); err != nil {
		return nil, err
	}
	return &Session{server: s, id: out.ID, label: label}, nil
}

// Session is a session on a server.
type Session struct {
	server    *Server
	id, label string
}

// Label is the name the session was made with.
func (s *Session) Label() string { return s.label }

// Kill ends the session and every program in it.
func (s *Session) Kill(ctx context.Context) error {
	return command.Run(ctx, s.server.argv("kill", s.id)...)
}

// Run starts argv as Start does and waits until the program finishes
// its first turn. If the wait fails, it still returns the block: the
// program runs on.
func (s *Session) Run(ctx context.Context, label, dir string, argv ...string) (*Block, error) {
	b, err := s.Start(ctx, label, dir, argv...)
	if err != nil {
		return nil, err
	}
	_, err = b.poll(ctx, turnAfter(time.Time{}))
	if err == nil {
		b.firstTurn = false
	}
	return b, err
}

// Start starts argv in dir in a new window labeled label and returns
// its block without waiting for the program. The new window becomes the
// session's active one, so whoever switches to the session sees the
// program; a person already watching the session is moved to it too.
func (s *Session) Start(ctx context.Context, label, dir string, argv ...string) (*Block, error) {
	var out struct {
		Blocks []string `json:"block_ids"`
	}
	args := append([]string{"run", "-s", s.id, "-c", dir, "--label", label, "--json", "--"}, argv...)
	if err := command.Decode(ctx, &out, s.server.argv(args...)...); err != nil {
		return nil, err
	}
	if len(out.Blocks) == 0 {
		return nil, fmt.Errorf("rex run: no block in the result")
	}
	return &Block{session: s, id: out.Blocks[0], label: label, firstTurn: true}, nil
}

// Blocks returns the session's blocks, each with what its program last
// reported. It returns plain BlockInfo, not Blocks: only Start and Run
// hand out a Block to talk to.
func (s *Session) Blocks(ctx context.Context) ([]BlockInfo, error) {
	var out struct {
		Blocks []struct {
			ID    string `json:"block_id"`
			Label string `json:"label"`
		} `json:"blocks"`
	}
	if err := command.Decode(ctx, &out, s.server.argv("block", "ls", "-s", s.id, "--short=false", "--json")...); err != nil {
		return nil, err
	}
	infos := make([]BlockInfo, len(out.Blocks))
	var wg sync.WaitGroup
	for i, o := range out.Blocks {
		infos[i].Label = o.Label
		b := &Block{session: s, id: o.ID, label: o.Label}
		// Each status is a round trip to the server, over ssh for a host.
		// A block that closed since the listing has no status; it shows
		// as unknown rather than failing the whole list.
		wg.Go(func() {
			if status, err := b.Status(ctx); err == nil {
				infos[i].Status = status
			}
		})
	}
	wg.Wait()
	return infos, nil
}

// BlockInfo is a block's label and what its program last reported.
type BlockInfo struct {
	Label  string
	Status Status
}

// String prints the label and status, as in "claude [done]: fix item 4".
func (i BlockInfo) String() string { return i.Label + " " + i.Status.String() }

// Block is a terminal in a session and the program in it. Every rex
// call on a block names its session too: without one, rex looks in the
// session of the terminal it runs in ($REX_BLOCK), not the block's.
//
// Status may run while a Send does; two Sends to one block may not.
type Block struct {
	session   *Session
	id, label string
	// firstTurn is true from Start until a report shows the program's
	// first turn ended. Until then an empty status means "not started
	// yet", not "idle", so Send must not type into it.
	firstTurn bool
}

// Status is a program's last OSC 7501 report; an empty State means it
// sent none.
type Status struct {
	State     string    `json:"state"` // idle, working, blocked, done, failed
	Msg       string    `json:"msg"`
	UpdatedAt time.Time `json:"updated_at"`
}

// String prints the state, "-" if the program sent no report, and the
// message if there is one: "[-]", "[done]", "[done]: fix item 4".
func (s Status) String() string {
	state := s.State
	if state == "" {
		state = "-"
	}
	if s.Msg == "" {
		return "[" + state + "]"
	}
	return "[" + state + "]: " + s.Msg
}

// Status returns the program's last report, read now.
func (b *Block) Status(ctx context.Context) (Status, error) {
	var out struct {
		Records []Status `json:"records"`
	}
	if err := command.Decode(ctx, &out, b.session.server.argv("block", "call", "-s", b.session.id, "-b", b.id, "program_status")...); err != nil {
		return Status{}, err
	}
	if len(out.Records) == 0 {
		return Status{}, nil
	}
	return out.Records[0], nil
}

func turnAfter(since time.Time) func(Status) bool {
	return func(status Status) bool {
		return status.State != "" && status.State != "working" && status.UpdatedAt.After(since)
	}
}

func (b *Block) poll(ctx context.Context, ok func(Status) bool) (Status, error) {
	// Rex has no stream of status changes yet, so poll asks every second,
	// well below an agent's turn.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		status, err := b.Status(ctx)
		// A deadline that ends rex mid-call kills it; the caller asked for
		// the deadline, not "signal: killed".
		if ctx.Err() != nil {
			return Status{}, fmt.Errorf("%s: %w", b.label, ctx.Err())
		}
		if err != nil {
			return Status{}, fmt.Errorf("%s: %w", b.label, err)
		}
		if ok(status) {
			return status, nil
		}
		select {
		case <-ctx.Done():
			return Status{}, fmt.Errorf("%s: %w", b.label, ctx.Err())
		case <-tick.C:
		}
	}
}

// Send pastes text as one message, presses Enter, and waits for the
// turn it began to end. It first waits for the program to stop working,
// so a message sent mid-turn doesn't take that turn's end for its own.
func (b *Block) Send(ctx context.Context, text string) error {
	idle := func(status Status) bool { return status.State != "working" }
	if b.firstTurn {
		idle = turnAfter(time.Time{})
	}
	before, err := b.poll(ctx, idle)
	if err != nil {
		return err
	}
	b.firstTurn = false
	event, err := json.Marshal(map[string]any{
		"session_id": b.session.id,
		"block_id":   b.id,
		"event":      map[string]any{"type": "paste", "payload": map[string]string{"text": text}},
	})
	if err != nil {
		return err
	}
	if err := command.Run(ctx, b.session.server.argv("api", "call", "-s", b.session.id, "block.event", string(event))...); err != nil {
		return fmt.Errorf("send to %s: %w", b.label, err)
	}
	if err := command.Run(ctx, b.session.server.argv("send-key", "-s", b.session.id, "-b", b.id, "enter")...); err != nil {
		return fmt.Errorf("send to %s: %w", b.label, err)
	}
	_, err = b.poll(ctx, turnAfter(before.UpdatedAt))
	return err
}

// Screen returns what the block shows, with its scrollback.
func (b *Block) Screen(ctx context.Context) (string, error) {
	out, err := command.Exec(ctx, nil, b.session.server.argv("capture", "-s", b.session.id, "-b", b.id, "--trim", "--unwrap")...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", b.label, err)
	}
	return string(out), nil
}
