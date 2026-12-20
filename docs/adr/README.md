# Architecture Decision Records

Each record captures the context and reasoning behind a significant decision. Records are immutable: to change a decision, supersede it with a new record rather than editing the old one.

| ADR | Title | Status |
| --- | --- | --- |
| [0001](0001-handle-info-snapshot.md) | Read a handle's state with Info(ctx) | Accepted |
| [0002](0002-option-struct.md) | Pass same-typed settings in an option struct | Accepted |
| [0003](0003-kovan-heals-itself.md) | kovan is a reconciler and fixes its own state | Accepted |
| [0004](0004-agent-rules.md) | Copy agent rules over boxd's guide | Accepted |
| [0005](0005-rex-narrow-waist.md) | rex reads and types, and never makes the caller wait | Accepted |
| [0006](0006-close-and-remove.md) | Close on the handle, Remove by name | Accepted |
| [0007](0007-load-and-check-history.md) | Load kovan and check the history | Accepted |
| [0008](0008-vm-lock.md) | Up and Start take a lock on the VM | Accepted |
| [0009](0009-petek-under-kovan.md) | petek holds VMs and tabs, kovan the agents | Accepted |
| [0010](0010-send-never-waits.md) | Send never waits, Wait reads the last send from the VM | Accepted |
| [0011](0011-backlog-flow.md) | Backlog items run one flow, and M gates mutant changes | Accepted |
| [0012](0012-split-killmatrix-and-mutant.md) | Split killmatrix and mutant into small packages | Accepted |
| [0013](0013-layer-by-decisions.md) | Layer mutation testing by decisions | Accepted |
| [0014](0014-pkg-over-internal.md) | Move standalone packages from internal/ to pkg/ | Accepted |
| [0015](0015-name-free-mutant-and-schemata.md) | Free `mutant` and `schemata` of alel's name | Accepted |
| [0016](0016-verdictcache-and-one-mutate.md) | Rework cache, pipeline and mutate | Accepted |
| [0017](0017-comment-rules.md) | Comments say what code cannot, and a check enforces the shape | Accepted |
| [0018](0018-wait-pairs-reply-from-hooks.md) | Wait pairs a message with its reply from Claude's hooks | Accepted |
| [0019](0019-dropped-log-and-immutable-backlog.md) | Single Dropped Log and Immutable Backlog Items | Accepted |
| [0020](0020-agent-adapters.md) | kovan pairs agy's replies too, through agent adapters | Accepted |
