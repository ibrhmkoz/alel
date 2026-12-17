---
title: "-diff takes a stale base while a merge is not committed"
status: open
labels: [cli, ci]
---

- **Files:** `tool/ci/main.go` (`BASE`), `cmd/alel/main.go` (`-diff`)
- **Problem:** `BASE` is `git merge-base HEAD origin/main`. During a merge that is not committed yet, `HEAD` is still the branch tip. So the base is the old merge base. On 2026-12-06, while merging main into #56, `make ci` used base `c5d1389`. The diff took in #54's code, already on main. Its survivor (`dedupeIgnored`, `==` → `>=`) failed `-strict` as if #56 made it. After the merge commit the base was `8216d56` and the survivor was gone.
- **Goal:** a mid-merge run checks only the branch's own change. For example, when `MERGE_HEAD` exists, take the merge base of `HEAD`, `MERGE_HEAD` and `origin/main`. Or alel warns that a merge is in progress and the diff may be too wide.
- **Done when:** a test runs `-diff` in a repo with an uncommitted merge of main and reports only the branch's lines (or prints the warning).
