# kovan ls does not show the PR an agent opened

- **From:** orchestrator, 2026-12-05.
- **Evidence:** to follow PRs #36 and #37 the orchestrator ran `kovan ls` and `gh pr list` side by side and matched branch names by hand.
- **Concern:** following an item from pick to merge needs two tools. It may belong in the flow command above kovan (working name `bal`, item flow-enforcement), not in kovan.
