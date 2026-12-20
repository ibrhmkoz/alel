# alel: the pure code in packages that call real tools gets no mutation gate

- **From:** orchestrator, 2026-12-08, PR #113.
- **Evidence:** the Makefile leaves pkg/rex, pkg/boxd, pkg/petek,
  pkg/kovan and cmd/kovan out of `make mutate`. A mutant there could
  reach boxd and make a VM. So their pure code is not gated either. In
  pkg/kovan that is `Watch`, `Answer.String`, the command lines and
  `OnlyAgent`. A run by hand (`alel -diff main ./pkg/kovan`) found real
  gaps: no test checked a failed turn's state.
- **Concern:** two ways out, maybe both:
  - In the code: move a pure core into a package of its own, as
    `pkg/claude` (then `pkg/claudehook`) was. It joins the gate. This is cheap, but it does
    not fit every small helper.
  - In alel: run each mutant's tests where the real tools cannot run,
    for example with a PATH that lacks them and no network. A mutant
    that reaches them then fails its test. This helps any repo with an
    IO shell. Take care: a test that skips when a tool is missing would
    pass, and hide the mutant.
