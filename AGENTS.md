# Agent guide for alel

## Tests: call the API, no wrapper helpers

A test calls the code under test directly, so the reader sees which API each line uses. Don't wrap calls in small helpers that hide the call and its error check:

```go
// No: the reader can't see that this is vm.Run.
func run(t *testing.T, vm *petek.VM, script string) string {
	t.Helper()
	out, err := vm.Run(t.Context(), script)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Yes: repeat the call and the error check.
out, err := vm.Run(ctx, "cat ~/.petek-e2e/rules.md")
if err != nil {
	t.Fatal(err)
}
assert.EqualText(t, out, "be brief\n")
```

When a test needs ceremony to check something (list everything, find one item, blank out fields that change, rebuild a value to print it), the code lacks an abstraction. Add it to the code, usually as a `String()`, and assert on that:

```go
// No: a helper that digs one VM out of the list and masks its name and TTL.
assert.Prints(t, entry(t, name), `...`)

// Yes: the VM's info prints itself.
info, err := vm.Info(ctx)
if err != nil {
	t.Fatal(err)
}
assert.Prints(t, info, `
	petek-e2e  running
	  shell [-]
`)
```

## Code that composes external tools: test against the real tools

When a package only composes CLIs (boxd, rex, ssh), don't put interfaces and fakes in front of them: the interfaces mirror the CLIs and the fakes only test themselves. Call the commands directly and test against the real tools in an e2e test behind an env var (see `pkg/petek/e2e_test.go` and the e2e command in README.md, Development). Keep only the parts that need no tool (validation, formatting) as fast tests.

## Naming: spell words out, avoid cryptic abbreviations

Use well-known abbreviations (`vm`, `ctx`, `err`, `cfg`, `dir`, `id`, `ttl`, `cmd`, `num`, loop indices `i`, `j`) and short receiver names, but spell out everything else. Don't invent two-letter shorthands like `ss`, `ms`, `bs`, `fl`, `st`, or `srv`:

```go
// No
ss, err := srv.Sessions(ctx, rex.SessionFilter{Label: name})

// Yes
sessions, err := server.Sessions(ctx, rex.SessionFilter{Label: name})
```

## Comments: say what the code cannot

Default to no comment. Keep an invariant, a reason (what broke, what was
tried) or a contract (units, sentinel values, zero value, idempotency). Cut
what short code already shows. Plain words, one idea per sentence, no `;`.
`make ci` checks the shape (`internal/commentlint`). [ADR-0017](docs/adr/0017-comment-rules.md)
has the rules and [docs/review-comments.md](docs/review-comments.md) the
review list.
