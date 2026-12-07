# ADR-0017: Comments say what code cannot, and a check enforces the shape

- **Status:** Accepted
- **Date:** 2026-12-07
- **Deciders:** Ibrahim Koz

## Context

The Go code has 2770 comment lines in 32700 lines. Many tell what short code
already shows. Many chain clauses with semicolons. Many repeat an ADR. A rule
that lives only in a doc gets broken again, so part of it becomes a check.

Go's standard library is the model. It comments an exported name in one or two
sentences, leaves the obvious ones bare, and puts the reasons inside function
bodies.

## Decision

### 1. What to keep

A comment must say something the code cannot:

- An invariant the types do not enforce: lock order, `nil` against empty,
  ID gaps, sort order.
- Why it is this way: what broke, what was tried, a quirk of ssh or Rex.
- A contract: units, sentinel values, zero value, idempotency, concurrency.

### 2. What to cut

- What a function of about ten lines does.
- A restatement of the name, the signature or the return type.
- Step-by-step narration of a body.
- The same rule in the package doc, the type, the method and the helper. Say
  it once, where it lives.
- A design essay that an ADR holds. Keep one line of reason and `(ADR-NNNN)`.
  Never leave only the link where a reader could trip.

### 3. How to write

- Plain words. One idea per sentence. About 15 words, never over 22.
- No `;`. No `, so`. No chain of `:` in a sentence. Split instead. One `:` before a
  list or a label is fine.
- Present tense, active voice: "Up makes", not "is made by Up".
- A doc comment starts with the name of what it documents.

### 4. Doc comments

- Exported name: one or two sentences. A second paragraph only for a real
  contract.
- No doc comment on `String`, `Error`, `Len`, `Less`, `Swap`, sentinel errors
  whose message says it all, self-evident constants, or self-evident fields. Keep one when the format or
  the order is not obvious: the glyph legend of `Matrix.String`, NaN order in
  a `Less`.
  Comment a field for its unit, its sentinel value, its default, or why it is
  `json:"-"`.
- Unexported name: none by default. Comment a trap, a precondition or a
  surprising result.
- Package doc: what the package does, plus the contracts that span it
  (idempotency, cross-process state, zero value, concurrency). No list of
  functions; `go doc` has it. `cmd/` docs say the purpose and the call.
- Test files: no doc comment on `Test*`. The name and the assertions are the
  spec. Keep a comment for fixture mechanics, an issue link, or an assertion
  that is looser than it looks.
- Directives (`//go:`, `//alel:ignore`, build tags) stay. An `//alel:ignore`
  reason is short, or absent when the code shows it.

### 5. Examples from this repo

A trivial helper loses its comment (`pkg/petek/tab.go`):

```go
// Before
// sentFile is where Send keeps the time for tab label, relative to the
// home directory.
func sentFile(label string) string { return ".petek/sent/" + label }

// After
func sentFile(label string) string { return ".petek/sent/" + label }
```

A package doc keeps the contracts and drops the function tour
(`pkg/petek/petek.go`):

```go
// Before: 16 lines, three paragraphs that tour Up, List, Remove, Start
// and FindTab.

// After
// Package petek runs programs in Rex tabs on throwaway boxd VMs.
// Each program reports its status over OSC 7501.
//
// A VM pairs a boxd machine with a Rex session on host NAME.petek over ssh.
// Up and Remove are idempotent. FindTab looks up a tab from any process.
// Send, Wait and Screen work across separate runs.
```

The API doc keeps the invariant, the body holds the reason (`pkg/matrix/matrix.go`):

```go
// Before
// Append adds the rows of sub to m. Ids in sub start at 1, as a matrix of
// one package does; they continue from the ids already in m. A mutant id
// continues from the last mutant's, not from the count: Pick leaves
// candidates out, and a reused id would mix two mutants' results. Ignored
// lines stay sorted, one reason per line.

// After
// Append merges sub into m and shifts sub's IDs past m's.
// Ignored lines stay sorted, with one reason per line.
...
	// Count from the last ID, not len(m.Mutants). Pick leaves gaps.
```

A doc that restates the test name goes (`pkg/petek/tab_test.go`):

```go
// Before
// A drop makes the call fail. Ride keeps trying while the VM and the
// tab are still there.
func TestRideKeepsTryingThroughDrops(t *testing.T) {

// After
func TestRideKeepsTryingThroughDrops(t *testing.T) {
```

### 6. Enforcement

A program checks what is mechanical. A reviewer checks what needs judgment.

**Mechanical: `internal/commentlint`.** A `package main` that walks the Go
files with `go/parser` and prints `file:line: message`. Each message says what
to fix. It needs no network, is deterministic, and runs in about 100 ms. The
Makefile target `commentlint` joins `check`, so `make ci` runs it with vet,
golangci-lint and the tests.

| Check | Fails when | Message |
| --- | --- | --- |
| test-doc | `Test*`, `Benchmark*` or `Fuzz*` has a doc comment | remove the doc comment on TestX; put the behavior in the name or inline |
| long-sentence | a prose sentence has over 22 words (doc and inline comments) | sentence has 29 words (max 22); split it |
| chained-clause | prose has `;`, `, so`, or two `: ` in one sentence | split into short sentences |
| doc-length | a doc comment is over 12 lines (package), 8 (exported), 4 (unexported); 8 for a `cmd/` package | keep the contract; move the essay to docs/adr/ |
| ignore-shape | an `//alel:ignore` reason is over 10 words, or is `as above`, `same` or `see above` | shorten the reason or drop it |

Line counts skip blank `//` lines. Field docs use the exported or unexported
cap. Inline body comments have no length cap. Sentence splitting ignores
dotted names (`m.Mutants`) and `e.g.`, `i.e.`.

Skipped: generated files, directives, indented code samples, URLs. A `: `
means colon and space, so `file:line` is safe. A rare table or protocol sample
may carry `//commentlint:ok <reason>`; a reviewer signs off on each one.
The form passes golangci-lint's comment-spacing rule.

Already covered by golangci-lint, so not repeated: the doc starts with the
name, the package comment form, directive form, comment spacing, spelling.

Rejected:

- Comment lines per code line. Noisy on small files, blind to a bloated block
  in a big file.
- Ban comments on small unexported functions. Real one-line reasons live there.
- A golangci-lint plugin. It needs a custom binary.
- A `go test` that walks the repo. Test caching hides edits in other dirs.

**Judgment: `docs/review-comments.md`.** A checklist the reviewer runs on
every PR that changes Go, against `git diff BASE -- '*.go'`:

1. Each added or changed comment holds an invariant, a reason or a contract.
2. No comment on a short helper unless it warns of a trap.
3. Obvious exported names and fields have none. A package doc states
   contracts, not a function list.
4. No essay that an ADR already holds. Plain words, active voice.
5. Each `//commentlint:ok` is justified.

`AGENTS.md` carries the short form, so an agent sees the rules when it writes.

**Rollout.** The check lands first with an allowlist of the directories not
yet cleaned. A new package is never on it, so no new debt starts. The cleanup
PRs do not edit the allowlist. Parallel PRs would conflict on it, and each
rebase restarts the one-hour bench check. The last PR empties the list and
deletes the allowlist code.

### 7. Cleanup must not change code

Each cleanup PR shows that the code is the same. `scripts/` holds a check that
parses every changed Go file before and after, prints each without comments,
and compares the two. `//go:` lines and build tags must match exactly. An
`//alel:ignore` must stay on the same line; its reason may change or go. A PR
that changes anything else fails it.

## Consequences

- Comments shrink. Reasons move into bodies or ADRs.
- A regression in shape fails `make ci` with a fix in the message.
- Judgment stays with the reviewer, who has a short list.
- The thresholds are a first guess. If a rule makes good comments worse, change
  the number in a new ADR, not in a comment.
