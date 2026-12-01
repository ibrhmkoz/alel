// Package rex drives Rex, the terminal multiplexer, through the rex CLI
// on PATH: the hosts this machine knows, sessions on a server, and the
// programs in their blocks (terminals), which it can talk to as a
// person at the keyboard does.
//
//	s, err := rex.Local().NewSession(ctx, "build", "/src/app")
//	b, err := s.Run(ctx, "claude", "/src/app", "claude", "--", "fix the build")
//	err = b.Send(ctx, "now run the tests") // returns when claude finishes
//	fmt.Print(b)                           // claude  done     <its last message>
//
// As in os/exec, Run and Send block until the program finishes its turn,
// and Start only starts it, for a caller that leaves it running; Wait
// waits for it later. A turn ends when the program reports, by Rex's
// Program Status Protocol (OSC 7501), any state but working; Claude
// Code and agy do. Every method honors ctx and leaves nothing running
// behind, so callers drive several blocks from their own goroutines,
// as in errgroup. Ending ctx stops the waiting, not the program, which
// runs on in Rex.
package rex

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ibrhmkoz/allele/internal/command"
)

// Hosts returns the labels of the hosts this machine knows.
func Hosts(ctx context.Context) ([]string, error) {
	var out struct {
		Hosts []struct {
			Host struct {
				Label string `json:"label"`
			} `json:"host"`
		} `json:"hosts"`
	}
	if err := decode(ctx, &out, "rex", "hosts", "list", "--json"); err != nil {
		return nil, err
	}
	labels := make([]string, len(out.Hosts))
	for i, h := range out.Hosts {
		labels[i] = h.Host.Label
	}
	return labels, nil
}

// AddHost adds host label, reached at endpoint, such as ssh://devbox.
func AddHost(ctx context.Context, label, endpoint string) error {
	return run(ctx, "rex", "hosts", "add", label, endpoint)
}

// RemoveHost removes host label.
func RemoveHost(ctx context.Context, label string) error {
	return run(ctx, "rex", "hosts", "remove", label)
}

// Server is a Rex server: this machine's, or a host's.
type Server struct {
	host string // a host's label; empty for this machine
}

// Local is this machine's server.
func Local() *Server { return &Server{} }

// Host is the server of host label, as in rex -S label.
func Host(label string) *Server { return &Server{host: label} }

func (s *Server) argv(args ...string) []string {
	if s.host == "" {
		return append([]string{"rex"}, args...)
	}
	return append([]string{"rex", "-S", s.host}, args...)
}

// Sessions returns the server's sessions.
func (s *Server) Sessions(ctx context.Context) ([]*Session, error) {
	var out struct {
		Sessions []struct {
			ID    string `json:"session_id"`
			Label string `json:"label"`
		} `json:"sessions"`
	}
	if err := decode(ctx, &out, s.argv("ls", "--json")...); err != nil {
		return nil, err
	}
	ss := make([]*Session, len(out.Sessions))
	for i, o := range out.Sessions {
		ss[i] = &Session{server: s, id: o.ID, label: o.Label}
	}
	return ss, nil
}

// NewSession makes session label, its first block a shell in dir.
func (s *Server) NewSession(ctx context.Context, label, dir string) (*Session, error) {
	var out struct {
		ID string `json:"session_id"`
	}
	if err := decode(ctx, &out, s.argv("new", label, "-c", dir, "--json")...); err != nil {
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
	return run(ctx, s.server.argv("kill", s.id)...)
}

// Run starts argv as Start does and waits until the program finishes
// its first turn. If the wait fails, it still returns the block: the
// program runs on.
func (s *Session) Run(ctx context.Context, label, dir string, argv ...string) (*Block, error) {
	b, err := s.Start(ctx, label, dir, argv...)
	if err != nil {
		return nil, err
	}
	return b, b.Wait(ctx)
}

// Start starts argv in dir, in a new window of the session labeled
// label, without taking focus from whoever watches the session, and
// returns its block once it is open. argv goes to the program as
// arguments, never through a shell.
func (s *Session) Start(ctx context.Context, label, dir string, argv ...string) (*Block, error) {
	var out struct {
		Blocks []string `json:"block_ids"`
	}
	args := append([]string{"run", "-s", s.id, "-c", dir, "--label", label, "--focus=false", "--json", "--"}, argv...)
	if err := decode(ctx, &out, s.server.argv(args...)...); err != nil {
		return nil, err
	}
	if len(out.Blocks) == 0 {
		return nil, fmt.Errorf("rex run: no block in the result")
	}
	return &Block{session: s, id: out.Blocks[0], label: label}, nil
}

// Blocks returns the session's blocks, each with what its program last
// reported.
func (s *Session) Blocks(ctx context.Context) ([]*Block, error) {
	var out struct {
		Blocks []struct {
			ID    string `json:"block_id"`
			Label string `json:"label"`
		} `json:"blocks"`
	}
	if err := decode(ctx, &out, s.server.argv("block", "ls", "-s", s.id, "--short=false", "--json")...); err != nil {
		return nil, err
	}
	bs := make([]*Block, len(out.Blocks))
	for i, o := range out.Blocks {
		bs[i] = &Block{session: s, id: o.ID, label: o.Label}
		// A block that closed since the listing has no status; it shows
		// as unknown rather than failing the whole list.
		if st, err := bs[i].readStatus(ctx); err == nil {
			bs[i].status = st
		}
	}
	return bs, nil
}

// Block is a terminal in a session and the program in it. Every rex
// call on a block names its session too: without one, rex looks in the
// session of the terminal it runs in ($REX_BLOCK), not the block's.
type Block struct {
	session   *Session
	id, label string
	status    Status // as of the last call that read it
	// sent is when the program last reported before the latest Send (or
	// zero after Start): Wait waits for a report after it.
	sent time.Time
}

// Status is what a program last reported by Rex's Program Status
// Protocol (OSC 7501). Claude Code and agy send it; an empty State
// means the program sent none.
type Status struct {
	State     string    `json:"state"` // idle, working, blocked, done, failed
	Msg       string    `json:"msg"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (b *Block) readStatus(ctx context.Context) (Status, error) {
	var out struct {
		Records []Status `json:"records"`
	}
	if err := decode(ctx, &out, b.session.server.argv("block", "call", "-s", b.session.id, "-b", b.id, "program_status")...); err != nil {
		return Status{}, err
	}
	if len(out.Records) == 0 {
		return Status{}, nil
	}
	return out.Records[0], nil
}

// Wait blocks until the program finishes the turn the latest Start or
// Send began: until it reports any state but working after that Start
// or Send. For a program that reports nothing, Wait returns when ctx
// ends. A finished turn returns at once, so Wait can be called again.
func (b *Block) Wait(ctx context.Context) error {
	// Rex has no stream of status changes yet, so Wait polls; a second
	// is well below an agent's turn.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		st, err := b.readStatus(ctx)
		// A deadline that ends rex mid-call kills it; the caller asked for
		// the deadline, not "signal: killed".
		if ctx.Err() != nil {
			return fmt.Errorf("%s: %w", b.label, ctx.Err())
		}
		if err != nil {
			return fmt.Errorf("%s: %w", b.label, err)
		}
		b.status = st
		if st.State != "" && st.State != "working" && st.UpdatedAt.After(b.sent) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s: %w", b.label, ctx.Err())
		case <-tick.C:
		}
	}
}

// Send types text into the block as one paste, presses Enter, and
// waits until the program finishes the turn it began: a message to an
// agent, a line to a shell. Text with newlines stays one message, as
// when pasted from the clipboard.
func (b *Block) Send(ctx context.Context, text string) error {
	st, err := b.readStatus(ctx)
	if err != nil {
		return fmt.Errorf("send to %s: %w", b.label, err)
	}
	b.status, b.sent = st, st.UpdatedAt
	event, err := json.Marshal(map[string]any{
		"session_id": b.session.id,
		"block_id":   b.id,
		"event":      map[string]any{"type": "paste", "payload": map[string]string{"text": text}},
	})
	if err != nil {
		return err
	}
	if err := run(ctx, b.session.server.argv("api", "call", "-s", b.session.id, "block.event", string(event))...); err != nil {
		return fmt.Errorf("send to %s: %w", b.label, err)
	}
	if err := run(ctx, b.session.server.argv("send-key", "-s", b.session.id, "-b", b.id, "enter")...); err != nil {
		return fmt.Errorf("send to %s: %w", b.label, err)
	}
	return b.Wait(ctx)
}

// Screen returns what the block shows, with its scrollback.
func (b *Block) Screen(ctx context.Context) (string, error) {
	out, err := command.Exec(ctx, nil, b.session.server.argv("capture", "-s", b.session.id, "-b", b.id, "--trim", "--unwrap")...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", b.label, err)
	}
	return string(out), nil
}

// String is the block's label, its program's state ("-" if it sent
// none) and message, as of the last call that read them.
func (b *Block) String() string {
	state := b.status.State
	if state == "" {
		state = "-"
	}
	return strings.TrimRight(fmt.Sprintf("%s  %-7s  %s", b.label, state, b.status.Msg), " ")
}

// decode runs argv and decodes its JSON output into v.
func decode(ctx context.Context, v any, argv ...string) error {
	out, err := command.Exec(ctx, nil, argv...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(argv[:min(len(argv), 4)], " "), err)
	}
	return nil
}

func run(ctx context.Context, argv ...string) error {
	_, err := command.Exec(ctx, nil, argv...)
	return err
}
