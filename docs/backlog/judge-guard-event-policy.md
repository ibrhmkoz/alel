---
title: judge-guard never starts: allow pull_request_target for it
status: open
labels: [ci, metric]
---

- **Files:** `.github/workflows/judge-guard.yml`, GitHub repository settings (owner only), `docs/adr/0011-backlog-flow.md`
- **Problem:** Since PR #51, every `judge-guard` run ends in 0 s with `startup_failure` and no job (runs 47645016520, 47646234766, 47646555430 and later). actionlint finds no error, and the repo allows all actions. GitHub blocks `pull_request_target` by default in public repos since 2026-12-02 unless an Actions event policy allows it ([changelog](https://github.blog/changelog/2026-11-02-pull_request_target-blocked-by-default-december-2), [docs](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target)). The symptoms match: zero jobs, "likely failed because of a workflow file issue". Not yet confirmed by fixing it. Effect: PR #53 was green on ci and bench but its author did not merge, since judge-guard never passed; the ruleset in ADR-0011 cannot require a check that never runs.
- **Goal:** the owner adds an event policy that allows `pull_request_target` for `.github/workflows/judge-guard.yml` only, by API or UI. If no such policy fits a user repo, find another way to run the guard from the base branch, and say why.
- **Progress (2026-12-06):** policy 24831 added (see ADR-0011). Run 47665702021 on #54 started and failed as it should: #54 touches `internal/killmatrix`. On #57, which does not touch the judge, it started and passed. Left: the ruleset.
- **Done when:** a PR run of judge-guard starts and passes on a PR that does not touch the judge, and fails on a throwaway PR that does; ADR-0011 says how the trigger is allowed; then the ruleset can be set.
