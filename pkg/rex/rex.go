// Package rex drives Rex, the terminal multiplexer, through the rex CLI
// on PATH. It talks to the programs in Rex's blocks as a person at the
// keyboard does.
//
// A [Server] is a Rex daemon, local or remote. A server holds sessions.
// A session holds blocks. A block is a terminal with a program in it.
//
// A host is not a Server. It is a record of a label and an endpoint, such
// as ssh://devbox. Rex keeps hosts in your home. Every device sees them.
// After [EnsureHost], [Remote] reaches the daemon on that machine.
//
//	s, err := rex.Local().NewSession(ctx, "build", "/src/app")
//	b, err := s.Start(ctx, "claude", "/src/app", "claude", "--", "fix the build")
//	status, err := b.Status(ctx)
//	screen, err := b.Screen(ctx)
//	err = b.Send(ctx, "now run the tests")
//
// Start waits until the program is up. Send and Press never wait.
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

// EnsureHost adds host label pointing to endpoint. If label exists, it
// keeps the existing endpoint.
func EnsureHost(ctx context.Context, label, endpoint string) error {
	return setHost(ctx, label, true, "hosts", "add", label, endpoint)
}

// InstallServer installs the Rex daemon on endpoint and records it as label.
func InstallServer(ctx context.Context, label, endpoint string) error {
	return command.Run(ctx, "rex", "server", "install", "--yes", "--label", label, endpoint)
}

// RemoveHost deletes host label. A host already gone is no error.
func RemoveHost(ctx context.Context, label string) error {
	return setHost(ctx, label, false, "hosts", "remove", label)
}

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

// hasHost ignores case, as Rex does.
func hasHost(ctx context.Context, label string) (bool, error) {
	hosts, err := Hosts(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, label) }), nil
}

// Server is a Rex daemon, local or remote.
type Server struct {
	host string // a host's label. Empty for this machine.
}

func Local() *Server { return &Server{} }

// Remote is the daemon on host label, as rex -S label reaches it. Record
// the host first with [EnsureHost].
func Remote(label string) *Server { return &Server{host: label} }

func (s *Server) argv(args ...string) []string {
	if s.host == "" {
		return append([]string{"rex"}, args...)
	}
	return append([]string{"rex", "-S", s.host}, args...)
}

// SessionFilter picks sessions. Zero fields match any session.
type SessionFilter struct {
	Label string // exact match. Labels need not be unique.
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
	// A session ID starts with its creation time.
	slices.SortFunc(sessions, func(a, b *Session) int { return strings.Compare(a.id, b.id) })
	return sessions, nil
}

// EnsureSession returns the oldest session labeled label, or makes one in
// dir. Concurrent calls may each make one. Each then closes its own and
// returns the oldest.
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
		// A failed Kill leaves a spare empty session. It harms nothing.
		_ = made.Kill(ctx)
		return sessions[0], nil
	}
	return made, nil
}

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

func (s *Session) Label() string { return s.label }

func (s *Session) Kill(ctx context.Context) error {
	return command.Run(ctx, s.server.argv("kill", s.id)...)
}

// Start runs argv in dir, in a new active tab labeled label. It returns
// once the program first reports. Then no text sent to it is lost. If the
// program never reports, Start waits until ctx ends. It still returns
// the block.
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
	b := &Block{session: s, id: out.Blocks[0], label: label}
	_, err := b.poll(ctx, func(status Status) bool { return status.State != "" })
	return b, err
}

// Block returns the block labeled label. It fails if none or several match.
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
		// Each Info is a round trip, over ssh for a host. Run them side by
		// side. A block may close after the listing. Then the list still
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

type BlockInfo struct {
	Label  string `json:"label"`
	Status Status `json:"status"`
}

func (i BlockInfo) String() string { return i.Label + " " + i.Status.String() }

// Block is a terminal in a session and the program in it. Every rex call
// names the session too. Without it, rex looks in the session of the
// terminal it runs in ($REX_BLOCK).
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

// String prints "[-]" for no report, else "[done]" or "[done]: fix item 4".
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

func (b *Block) Label() string { return b.label }

func (b *Block) Info(ctx context.Context) (BlockInfo, error) {
	status, err := b.Status(ctx)
	if err != nil {
		return BlockInfo{}, err
	}
	return BlockInfo{Label: b.label, Status: status}, nil
}

// Status reads the program's last report now.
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
// Pass Status{} to accept the first report.
func (b *Block) Wait(ctx context.Context, after Status) (Status, error) {
	return b.poll(ctx, func(status Status) bool {
		return status.State != "" && status.State != "working" && status.UpdatedAt.After(after.UpdatedAt)
	})
}

func (b *Block) poll(ctx context.Context, ok func(Status) bool) (Status, error) {
	// Rex has no status stream yet.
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

// Exists reports whether this block is still open, by id. Another block
// with the same label does not count.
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

// Close ends the block and its program. Closing twice is fine.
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

func (b *Block) Screen(ctx context.Context) (string, error) {
	out, err := command.Exec(ctx, nil, b.session.server.argv("capture", "-s", b.session.id, "-b", b.id, "--trim", "--unwrap")...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", b.label, err)
	}
	return string(out), nil
}
