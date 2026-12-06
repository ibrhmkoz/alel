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
//	b, err := s.Start(ctx, "claude", "/src/app", "claude", "--", "fix the build")
//	status, err := b.Status(ctx)
//	screen, err := b.Screen(ctx)
//	err = b.Send(ctx, "now run the tests")
//
// rex only reads and types. Start waits until the program is up. Send
// and Press never wait. The caller decides when to type. Wait helps a
// caller that wants to block.
//
// Status needs a program that reports through OSC 7501, as Claude Code
// and agy do.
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
	return setHost(ctx, label, true, "hosts", "add", label, endpoint)
}

// RemoveHost deletes the record of host label. A host already gone is
// no error.
func RemoveHost(ctx context.Context, label string) error {
	return setHost(ctx, label, false, "hosts", "remove", label)
}

// setHost runs rex args unless host label already exists as want says.
func setHost(ctx context.Context, label string, want bool, args ...string) error {
	ok, err := hasHost(ctx, label)
	if err != nil || ok == want {
		return err
	}
	err = command.Run(ctx, append([]string{"rex"}, args...)...)
	if err == nil {
		return nil
	}
	// Another caller may have done it meanwhile. Then rex fails, but the
	// host is as we want.
	if ok, checkErr := hasHost(ctx, label); checkErr == nil && ok == want {
		return nil
	}
	return err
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

// Sessions returns the sessions that match filter, oldest first.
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
	// A session ID starts with the time it was made. So sorting by ID
	// puts the oldest first.
	slices.SortFunc(sessions, func(a, b *Session) int { return strings.Compare(a.id, b.id) })
	return sessions, nil
}

// EnsureSession returns the oldest session labeled label. If there is
// none, it makes one in dir. Calls at once may each make one. Then each
// closes its own and all return the oldest.
func (s *Server) EnsureSession(ctx context.Context, label, dir string) (*Session, error) {
	sessions, err := s.Sessions(ctx, SessionFilter{Label: label})
	if err != nil {
		return nil, err
	}
	if len(sessions) > 0 {
		return sessions[0], nil
	}
	made, err := s.NewSession(ctx, label, dir)
	if err != nil {
		return nil, err
	}
	sessions, err = s.Sessions(ctx, SessionFilter{Label: label})
	if err != nil {
		return nil, err
	}
	if len(sessions) > 0 && sessions[0].id != made.id {
		// If Kill fails, a spare empty session stays. It harms nothing.
		_ = made.Kill(ctx)
		return sessions[0], nil
	}
	return made, nil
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

// Start runs argv in dir, in a new tab labeled label. The tab becomes
// the active one. Start returns once the program first reports, so no
// text sent to it is lost. If the program never reports, Start waits
// until ctx ends. It still returns the block, unless ctx ended before
// rex run answered. Then the block is nil.
func (s *Session) Start(ctx context.Context, label, dir string, argv ...string) (*Block, error) {
	var out struct {
		Blocks []string `json:"block_ids"`
	}
	args := append([]string{"run", "-s", s.id, "-c", dir, "--label", label, "--json", "--"}, argv...)
	if err := command.Decode(ctx, &out, s.server.argv(args...)...); err != nil {
		// A deadline that ends inside rex run kills it. Report the
		// deadline, as poll does, not "signal: killed".
		if ctx.Err() != nil {
			return nil, fmt.Errorf("start %s: %w", label, ctx.Err())
		}
		return nil, err
	}
	if len(out.Blocks) == 0 {
		return nil, fmt.Errorf("rex run: no block in the result")
	}
	b := &Block{session: s, id: out.Blocks[0], label: label}
	_, err := b.poll(ctx, func(status Status) bool { return status.State != "" })
	return b, err
}

// Block returns the block labeled label. It fails if none or several
// have that label.
func (s *Session) Block(ctx context.Context, label string) (*Block, error) {
	blocks, err := s.blocks(ctx)
	if err != nil {
		return nil, err
	}
	var found []*Block
	for _, b := range blocks {
		if b.label == label {
			found = append(found, b)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("no block labeled %q in session %s", label, s.label)
	case 1:
		return found[0], nil
	default:
		return nil, fmt.Errorf("%d blocks labeled %q in session %s", len(found), label, s.label)
	}
}

func (s *Session) blocks(ctx context.Context) ([]*Block, error) {
	var out struct {
		Blocks []struct {
			ID    string `json:"block_id"`
			Label string `json:"label"`
		} `json:"blocks"`
	}
	if err := command.Decode(ctx, &out, s.server.argv("block", "ls", "-s", s.id, "--short=false", "--json")...); err != nil {
		return nil, err
	}
	blocks := make([]*Block, len(out.Blocks))
	for i, o := range out.Blocks {
		blocks[i] = &Block{session: s, id: o.ID, label: o.Label}
	}
	return blocks, nil
}

// Info returns the session's label and each block's Info. A block that
// closes meanwhile shows only its label.
func (s *Session) Info(ctx context.Context) (SessionInfo, error) {
	blocks, err := s.blocks(ctx)
	if err != nil {
		return SessionInfo{}, err
	}
	infos := make([]BlockInfo, len(blocks))
	var wg sync.WaitGroup
	for i, b := range blocks {
		// Each Info is a round trip to the server, over ssh for a host.
		// So they run side by side. A block may close after the listing.
		// Then it has no status. It shows as unknown, and the list still
		// succeeds.
		wg.Go(func() {
			info, err := b.Info(ctx)
			if err != nil {
				info = BlockInfo{Label: b.label}
			}
			infos[i] = info
		})
	}
	wg.Wait()
	return SessionInfo{Label: s.label, Blocks: infos}, nil
}

// SessionInfo is a session's label and its blocks.
type SessionInfo struct {
	Label  string      `json:"label"`
	Blocks []BlockInfo `json:"blocks"`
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
	Label  string `json:"label"`
	Status Status `json:"status"`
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

// Label is the label the block was started with. Reading it needs no
// call to Rex.
func (b *Block) Label() string { return b.label }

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

// Wait waits for a report that is not working and is newer than after.
// Pass the last status you read, or Status{} for the first report.
func (b *Block) Wait(ctx context.Context, after Status) (Status, error) {
	return b.poll(ctx, func(status Status) bool {
		return status.State != "" && status.State != "working" && status.UpdatedAt.After(after.UpdatedAt)
	})
}

func (b *Block) poll(ctx context.Context, ok func(Status) bool) (Status, error) {
	// Rex has no status stream yet. So poll asks once a second.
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

// Send pastes text and presses Enter. It does not wait.
func (b *Block) Send(ctx context.Context, text string) error {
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
	return b.Press(ctx, "enter")
}

// Press sends keys, such as "esc", "ctrl+c" or "enter".
func (b *Block) Press(ctx context.Context, keys ...string) error {
	args := append([]string{"send-key", "-s", b.session.id, "-b", b.id}, keys...)
	if err := command.Run(ctx, b.session.server.argv(args...)...); err != nil {
		return fmt.Errorf("press keys in %s: %w", b.label, err)
	}
	return nil
}

// Exists reports whether this block is still open, by its id: another
// block with the same label does not count. A block whose session is
// gone is closed too. It fails if Rex can't be asked.
func (b *Block) Exists(ctx context.Context) (bool, error) {
	sessions, err := b.session.server.Sessions(ctx, SessionFilter{Label: b.session.label})
	if err != nil {
		return false, err
	}
	if !slices.ContainsFunc(sessions, func(s *Session) bool { return s.id == b.session.id }) {
		return false, nil
	}
	blocks, err := b.session.blocks(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(blocks, func(o *Block) bool { return o.id == b.id }), nil
}

// Close ends the block and its program. Closing it twice is fine.
func (b *Block) Close(ctx context.Context) error {
	blocks, err := b.session.blocks(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(blocks, func(o *Block) bool { return o.id == b.id }) {
		return nil
	}
	return command.Run(ctx, b.session.server.argv("block", "close", "-s", b.session.id, b.id)...)
}

// Screen returns what the block shows, with its scrollback.
func (b *Block) Screen(ctx context.Context) (string, error) {
	out, err := command.Exec(ctx, nil, b.session.server.argv("capture", "-s", b.session.id, "-b", b.id, "--trim", "--unwrap")...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", b.label, err)
	}
	return string(out), nil
}
