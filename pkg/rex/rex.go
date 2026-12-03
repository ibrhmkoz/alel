// Package rex drives Rex, the terminal multiplexer, through the rex CLI
// on PATH. It talks to the programs in Rex's blocks as a person at the
// keyboard does.
//
// A [Server] is a running Rex daemon. [Local] is the one on this
// machine. [Remote] is the one on a remote machine. A server holds
// sessions, and a session holds blocks: [Server] → [Session] → [Block].
// A block is a terminal with a program in it.
//
// A host is not a Server. It is a record: a label and how to reach a
// remote machine, such as ssh://devbox. Rex keeps hosts in your home,
// so every device that follows it sees them. [EnsureHost] makes one.
// Then rex -S label, the Rex app's Switch Host and [Remote] all reach
// the daemon on that machine.
//
//	s, err := rex.Local().NewSession(ctx, "build", "/src/app")
//	b, err := s.Run(ctx, "claude", "/src/app", "claude", "--", "fix the build")
//	err = b.Send(ctx, "now run the tests")
//
// Run and Send block until the program ends its turn. The program tells
// Rex its state through Rex's Program Status Protocol (OSC 7501). A turn
// ends when it reports any state but working. Ending ctx stops the
// waiting, not the program. The program runs on in Rex.
//
// Run and Send need a program that speaks this protocol, as Claude Code
// and agy do. Only the program knows when it is ready or done. A program
// that never reports, such as a plain shell, never ends a turn. Then Run
// and Send wait until ctx ends. Start, Status and Screen work with any
// program.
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

// hasHost reports whether a host of label exists. It ignores case, as
// Rex does.
func hasHost(ctx context.Context, label string) (bool, error) {
	hosts, err := Hosts(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, label) }), nil
}

// Server is a running Rex daemon. It holds sessions. It runs on this
// machine ([Local]) or on a remote host ([Remote]).
type Server struct {
	host string // a host's label. Empty for this machine.
}

// Local is the Rex daemon on this machine.
func Local() *Server { return &Server{} }

// Remote is the Rex daemon on the remote host with label, as rex -S label
// reaches it. Record the host first with [EnsureHost].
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
	Label string // exact match. Labels need not be unique, so several sessions may match.
}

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

// NewSession makes session label. Its first block is a shell in dir.
func (s *Server) NewSession(ctx context.Context, label, dir string) (*Session, error) {
	var out struct {
		ID string `json:"session_id"`
	}
	if err := command.Decode(ctx, &out, s.argv("new", label, "-c", dir, "--json")...); err != nil {
		return nil, err
	}
	return &Session{server: s, id: out.ID, label: label}, nil
}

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

// Run starts argv as Start does. Then it waits until the program
// finishes its first turn. If the wait fails, Run still returns the
// block, because the program runs on.
func (s *Session) Run(ctx context.Context, label, dir string, argv ...string) (*Block, error) {
	b, err := s.Start(ctx, label, dir, argv...)
	if err != nil {
		return nil, err
	}
	// No report yet means the program is still starting. That is not the
	// end of a turn.
	_, err = b.poll(ctx, func(status Status) bool { return status.State != "" && status.State != "working" })
	return b, err
}

// Start starts argv in dir, in a new window labeled label. It returns
// the block without waiting for the program. The new window becomes the
// session's active one. So whoever switches to the session sees the
// program. A person already watching the session moves to it too.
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
	return &Block{session: s, id: out.Blocks[0], label: label}, nil
}

// Info returns the session's label and its blocks, each as Block.Info
// reads it. A block that closes mid-read shows only its label.
func (s *Session) Info(ctx context.Context) (SessionInfo, error) {
	var out struct {
		Blocks []struct {
			ID    string `json:"block_id"`
			Label string `json:"label"`
		} `json:"blocks"`
	}
	if err := command.Decode(ctx, &out, s.server.argv("block", "ls", "-s", s.id, "--short=false", "--json")...); err != nil {
		return SessionInfo{}, err
	}
	infos := make([]BlockInfo, len(out.Blocks))
	var wg sync.WaitGroup
	for i, o := range out.Blocks {
		b := &Block{session: s, id: o.ID, label: o.Label}
		// Each Info is a round trip to the server, over ssh for a host.
		// So they run side by side. A block may close after the listing.
		// Then it has no status. It shows as unknown, and the list still
		// succeeds.
		wg.Go(func() {
			info, err := b.Info(ctx)
			if err != nil {
				info = BlockInfo{Label: o.Label}
			}
			infos[i] = info
		})
	}
	wg.Wait()
	return SessionInfo{Label: s.label, Blocks: infos}, nil
}

// SessionInfo is a session's label and its blocks.
type SessionInfo struct {
	Label  string
	Blocks []BlockInfo
}

// String prints the label, then one indented line per block.
func (i SessionInfo) String() string {
	var b strings.Builder
	b.WriteString(i.Label)
	for _, block := range i.Blocks {
		fmt.Fprintf(&b, "\n  %s", block)
	}
	return b.String()
}

// BlockInfo is a block's label and what its program last reported.
type BlockInfo struct {
	Label  string
	Status Status
}

// String prints the label and status, as in "claude [done]: fix item 4".
func (i BlockInfo) String() string { return i.Label + " " + i.Status.String() }

// Block is a terminal in a session and the program in it. Every rex
// call on a block names its session too. Without it, rex looks in the
// session of the terminal it runs in ($REX_BLOCK), not the block's.
//
// Status may run while a Send does. Two Sends to one block may not.
type Block struct {
	session   *Session
	id, label string
}

// Status is a program's last OSC 7501 report. An empty State means it
// sent none.
type Status struct {
	State     string    `json:"state"` // idle, working, blocked, done, failed
	Msg       string    `json:"msg"`
	UpdatedAt time.Time `json:"updated_at"`
}

// String prints the state and the message, if there is one. A program
// that sent no report prints as "-". Examples: "[-]", "[done]",
// "[done]: fix item 4".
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

// Info returns the block's label and its program's last report, read now.
func (b *Block) Info(ctx context.Context) (BlockInfo, error) {
	status, err := b.Status(ctx)
	if err != nil {
		return BlockInfo{}, err
	}
	return BlockInfo{Label: b.label, Status: status}, nil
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

func (b *Block) poll(ctx context.Context, ok func(Status) bool) (Status, error) {
	// Rex has no stream of status changes yet. So poll asks every second.
	// An agent's turn takes much longer than that.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		status, err := b.Status(ctx)
		// A deadline that ends mid-call kills rex. Report the deadline,
		// which the caller asked for, not "signal: killed".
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
// turn it began to end. If the program is busy, Send waits for it first.
// Otherwise the end of that turn would look like the end of ours.
func (b *Block) Send(ctx context.Context, text string) error {
	// No report yet means the program is still starting. Text typed now
	// would be lost.
	before, err := b.poll(ctx, func(status Status) bool { return status.State != "" && status.State != "working" })
	if err != nil {
		return err
	}
	if err := b.submit(ctx, text); err != nil {
		return err
	}
	// A short turn can start and end between two polls. Then we never see
	// it working. A report newer than before shows it ran.
	_, err = b.poll(ctx, func(status Status) bool { return status.State != "working" && status.UpdatedAt.After(before.UpdatedAt) })
	return err
}

// submit pastes text as one message and presses Enter.
func (b *Block) submit(ctx context.Context, text string) error {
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
	return nil
}

// Screen returns what the block shows, with its scrollback.
func (b *Block) Screen(ctx context.Context) (string, error) {
	out, err := command.Exec(ctx, nil, b.session.server.argv("capture", "-s", b.session.id, "-b", b.id, "--trim", "--unwrap")...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", b.label, err)
	}
	return string(out), nil
}
