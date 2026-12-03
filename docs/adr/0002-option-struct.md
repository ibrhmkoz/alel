# ADR-0002: Pass same-typed settings in an option struct

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** Ibrahim Koz

## Context

Some functions take several settings of the same type. Passed one by
one, they are easy to swap, and the compiler can't tell. Go handles
this with an option struct as the last argument:

| Call | Option struct |
| --- | --- |
| `os.StartProcess(name, argv, attr)` | `*os.ProcAttr` |
| `jpeg.Encode(w, m, o)` | `*jpeg.Options` |
| `gif.Encode(w, m, o)` | `*gif.Options` |

Google's Go style guide says the same. Under "Function argument lists":
"adjacent parameters of the same type become easier to confuse." Under
"Option structure", a struct literal "includes both fields and values
for each argument, which makes them self-documenting and harder to
swap."

Our case is `boxd.Ensure`. A machine needs a snapshot (`"alel-base"`)
and a TTL (`"7d"`). Both are strings. Passed in order, a swap compiles
and fails only when boxd says snapshot "7d" does not exist.

## Decision

When a function takes two or more settings of the same type, pass them
in an option struct. `ctx` and the main subject, like a machine's name,
stay plain arguments.

```go
boxd.Ensure(ctx, "feat-a", boxd.Spec{Snapshot: "alel-base", TTL: "7d", Labels: labels})
```

Name the struct for what it holds. `boxd.Spec` describes the machine
`Ensure` should make, as a Kubernetes `spec` does. Other names fit
worse:

- `Options` reads as optional tweaks, like `jpeg.Options`. But a
  machine can't be made without `Snapshot`.
- `Config` reads as settings of something long-lived. And `kovan.Config`
  already holds a repo's settings. `Up` takes a `Config` and builds a
  `Spec`, so the two names must differ.
- `Attr`, as in `os.ProcAttr`, lists traits. It doesn't say "make this".

## Consequences

- Each value is named where it is passed. A swap can't happen.
- Each field gets its own doc comment.
- A new field does not break callers.
- One more type per function that needs it.

## Alternatives considered

- **Plain arguments**, like `Ensure(ctx, name, snapshot, ttl, labels)`.
  Shortest, but two strings side by side can be swapped silently.
- **Variadic options**, like `Ensure(ctx, name, WithTTL("7d"))`. Needs a
  type and a function per option. That is more code than a struct for
  the same result.
- **Named string types**, like `type Snapshot string`. Stops the swap
  too, but every caller has to convert, and it adds a type per setting.
