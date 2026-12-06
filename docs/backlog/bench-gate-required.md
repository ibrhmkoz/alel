---
title: Make the bench gate required and out of the PR's reach
status: in-progress
assignee: bench-gate-required
labels: [ci, metric]
---

- **Files:** `.github/workflows/bench.yml`, `.github/workflows/ci.yml`, GitHub repository settings (owner only)
- **Problem:** Two holes left open by PR #40.
  - The gate is not required. A red `bench` check does not block `gh pr merge`. Today it only warns.
  - On `pull_request`, GitHub runs `bench.yml` from the PR branch, not from main. A PR can change `internal/mutant` to lower M and, in the same PR, set the bench step to `exit 0`. The check goes green. The guard "a PR that changes `bench.yml` needs a human" does not help: `bench.yml` itself runs that guard, and the PR can delete it.
- **Options to check (none verified for a personal repo):**
  - A ruleset or branch protection on main that requires `ci` and `bench` to pass. Only the owner can set it. This closes the first hole.
  - Ruleset "required workflows", which runs a workflow file from a fixed ref (main). It may need an organization account.
  - `pull_request_target`, which runs the workflow from main. But it runs with a write token and secrets, and the bench runs the PR's code. This is the known "pwn request" risk. If used: the job that runs PR code gets no token and no secrets, and a second job with write access only posts the comment from an artifact.
- **Goal:** pick the option that works for `ibrhmkoz/alel`, with sources, and set it up. Write the owner's steps if a setting is needed.
- **Done when:** a PR that edits `bench.yml` to skip the bench cannot merge without the owner, shown with a throwaway PR; `ci` and `bench` are required on main; ADR-0011 says how the gate is enforced.
- **Update (2026-12-06):** PR #40 already reads the judge from the base commit and runs each rep in fresh dirs. Still open: the required check, and a PR must not be able to skip the bench. The owner applies any repository setting; the agent writes the steps.
