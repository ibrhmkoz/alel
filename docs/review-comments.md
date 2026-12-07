# Review checklist: Go comments

Run on every PR that changes Go, against `git diff BASE -- '*.go'`. The rules
are in [ADR-0017](adr/0017-comment-rules.md). `make commentlint` already
checks sentence length, `;` and `, so`, doc length, test docs and
`//alel:ignore` reasons. This list is what a program cannot see.

1. Each added or changed comment holds an invariant, a reason or a contract.
   It does not say what the next ten lines do.
2. No comment on a short helper unless it warns of a trap.
3. Obvious exported names and fields have none. A package doc states
   contracts, not a list of functions.
4. No essay that an ADR already holds. One line of reason and `(ADR-NNNN)`
   stay, so the reader is not sent away to learn a trap.
5. Plain words, active voice, one idea per sentence.
6. Each `//commentlint:ok` has a reason that a reader accepts. One on the
   line above also covers a trailing comment. Use it when editing that line
   would put its code into the mutation diff.
7. When a comment is cut, ask: did it hold a reason or an invariant? Move it
   to the code that needs it, or keep it.
