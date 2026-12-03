# ADR-0001: Read a handle's state with Info(ctx)

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** Ibrahim Koz

## Context

Our packages wrap live things: VMs, Rex sessions and blocks, boxd
machines. Each needs a way to show its state. Go code solves this with
one pair, again and again. A handle does IO. One method on it returns a
plain value: the state at that moment.

| Handle (does IO) | Method | Value (state at one moment) |
| --- | --- | --- |
| `*os.File` | `Stat()` | `os.FileInfo` |
| `fs.DirEntry` | `Info()` | `fs.FileInfo` |
| `*os.Process` | `Wait()` | `*os.ProcessState` |
| `*sql.DB` | `Stats()` | `sql.DBStats` |
| Docker `*client.Client` | `ContainerInspect(ctx, id)` | `container.InspectResponse` |

None of these share an interface. They share only the shape. We take
the same shape.

The value type has two jobs:

1. It gives a copy of the handle's state without opening up the handle.
   Its fields stay private, and it needs no getters.
2. Its `String()` makes tests and debugging easy. One `assert.Prints`
   checks many fields, and the test reads like a spec. A `%v` in a log
   or a debugger shows the whole state.

`kovan ls` uses the values too. It reads all VMs in parallel, then
prints one list.

We asked: could `assert.Prints` also take `String(ctx) string`? Then a
handle could print itself, and we would need no value type. We said no.
See Alternatives.

What was wrong was that each pair was built in its own way.
`Session.Blocks` built `BlockInfo` itself; `Block` had no `Info`. One rex
test printed a raw slice with `fmt.Sprint`. One boxd test fetched every
machine to find one.

## Decision

To read a handle's state, call `Info(ctx) (XInfo, error)`. `XInfo` is a
plain value with `String()`. A test calls `Info`, checks the error, then
calls `assert.Prints` on the value. `assert.Prints` still takes only
`fmt.Stringer`.

Add `Info` to a handle only when some code needs it.

## Consequences

- Handles keep their fields private. Tests and logs still see their
  state.
- A repository can save the value instead of reaching into the handle.
  This is the Serialization Proxy pattern (Effective Java, Item 90). To
  load it back, the value must hold all the handle needs.
- Every pair has the same shape. Go's standard library uses it too.
- Each test line shows the IO call and its error check.
- `String()` stays fast and does no IO. `fmt` calls it for every `%v`
  and every log line.
- A handle that needs `Info` also needs a value type.
- Done with this record:
  - `Block.Info` returns `BlockInfo`.
  - `Session.Info` returns `SessionInfo`. It replaces `Session.Blocks`,
    since a session is a collection of blocks.
  - `Machine.Info` returns `boxd.Info`, which now has `String()`.
  - `VM.Info` reads its status from boxd. It used to always say
    `running`.

## Alternatives considered

- **`assert.Prints` also takes `String(ctx) string`.** Go can't list two
  method sets in one type constraint. So `Prints` would take `any`, and a
  wrong type would fail only when the test runs. `String(ctx)` has no
  error result, so a failed ssh call would be lost or panic. The IO would
  hide inside an assert. And a log line with `%v` could not call it,
  since `fmt` has no ctx to pass.
