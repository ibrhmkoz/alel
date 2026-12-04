# ADR-0006: Close on the handle, Remove by name

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** Ibrahim Koz

## Context

We had to place `Close` for a Rex block. A session holds blocks. So
`s.Close(ctx, b)` looked right: you remove an item from its collection.

Go draws a line here:

| Kind | Example | Where it lives |
| --- | --- | --- |
| End what a handle points to | `f.Close()`, `conn.Close()`, `p.Kill()` | method on the handle |
| Delete a thing by its name | `os.Remove(name)` | package function |

`os.File` has no `Remove`. `os.Remove` needs no open file.

## Decision

- Ending a resource you hold is a method on its handle: `b.Close()`,
  `s.Kill()`.
- Deleting a resource by name is a package function: `boxd.Remove(name)`,
  `rex.RemoveHost(label)`.
- We add the other form only when a caller needs it.

## Consequences

- `b.Close` matches `s.Kill`. It also matches Rex's own `rex block
  close`.
- A function that holds only a `*Block` can close it.
- You can't pass one session's block to another session.
- `boxd.Remove` needs no `Machine`. Getting one would wake the VM.
- A closed `b` is still in hand. Go can't take it back. Closing it again
  succeeds. Other calls on it fail.

## Alternatives considered

- **`s.Close(ctx, b)`.** It clashes with `s.Kill`. It allows
  `s1.Close(ctx, blockOfS2)`. And the caller still holds `b`.
- **`m.Remove()` too.** No caller has a `Machine` when it deletes one.
  `kovan rm` has only a name.
