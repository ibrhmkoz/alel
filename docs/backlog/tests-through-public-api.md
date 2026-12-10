---
title: Every test goes through the public API
status: open
labels: [tests]
---

- **Files:** every `*_test.go` in package `X`, not `X_test`. Today, by
  directory: cmd/alel 7, cmd/bench 9, cmd/faults 2, cmd/kovan 1,
  internal/alel 2, tool/commentlint 1, tool/release 1,
  pkg/boxd 3, pkg/gotest 1, pkg/kill 2, pkg/petek 3, pkg/petek/history 1,
  tool/samecode 1, tool/repolint 1, tool/devbox 1. Find them with
  `grep -L '^package .*_test$' $(git ls-files '*_test.go')`.
- **Problem:** these tests call unexported helpers. They pin how a
  package works, not what it offers. A refactor breaks them, and they
  can pass while the API is wrong. pkg/kovan moved first (PR #113).
- **Goal:** each test lives in `package X_test` and calls only what `X`
  exports. When a test needs a private helper, that helper is a real
  capability: export it, or move it to a package of its own. Enforce it
  as code: turn on golangci's `testpackage` linter.
- **Notes:**
  - A `main` package cannot be imported. Its tests run the built binary,
    or `main` shrinks to a call into a package that tests can import.
  - Fixtures under `pkg/mutate/testdata` and `cmd/faults/testdata` are
    mutation targets, not tests of ours. Leave them, and exclude them
    from the linter.
  - Add the rule to AGENTS.md next to "call the API, no wrapper helpers".
- **Done when:** `testpackage` is on, `make ci` passes, and AGENTS.md
  states the rule.
