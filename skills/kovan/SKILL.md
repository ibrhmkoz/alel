---
name: kovan
description: Hand coding tasks to agents (Claude Code or agy) on throwaway boxd VMs with the `kovan` CLI, one VM per task, and talk to them until each opens a PR. Use when the user wants backlog items, issues or tasks done in parallel on VMs, wants to send a follow-up to an agent on a VM, check what it is doing, or clean the VMs up.
---

# kovan: one VM per task, an agent in each

`kovan` makes a VM from the repo's boxd snapshot, starts an agent in a
tab of the VM's Rex session, and lets you talk to it. The user can
watch any agent live in the Rex app (Switch Host: `NAME.petek`).

Run it inside the repo. Every command takes the VM's `NAME`: lowercase
letters, digits and dashes; it starts with a letter, does not end with a
dash, 2 to 63 characters (boxd's rule). A legacy slug starts with a
number, so prefix it: `item-14-ignore-reporting`, not `14-ignore-reporting`.

```sh
kovan run NAME claude "TASK"       # VM NAME (made if missing) + Claude on TASK
kovan wait NAME                    # until the agent answers the last send; prints its status, then the reply
kovan screen NAME                  # what the agent's tab shows now
kovan read NAME PATH               # a file on the VM, such as the agent's report; PATH absolute or relative to home
kovan send NAME "MESSAGE"          # a follow-up; returns at once, prints nothing
kovan send NAME - <<'EOF'          # a long or multi-line message, from stdin
...
EOF
kovan ls                           # every VM and what each agent is doing
kovan rm NAME                      # VM gone; safe to repeat
```

- `run` takes `claude` or `agy`. With one agent on a VM, `send`, `wait`
  and `screen` find it alone. With more, name its tab: `kovan wait NAME claude-2`.
- `send` never waits. You can send to a busy agent: it takes the
  message now, or after its turn. Use `wait` after `send` to get the
  answer. For Claude, `wait` ends at the turn that took your message,
  even if it was queued (ADR-0018). For agy, `wait` may end at the end
  of the turn it was in. If that answer is not to your message, `wait`
  again.
- `wait` prints a line like `claude [done]` or `agy [blocked]: ...`.
  For Claude, the reply follows on the next lines. `[done]: guessed
  reply` means the log could not confirm the pairing. Check
  `kovan screen NAME`.
  `blocked` means the agent asks something: read `kovan screen NAME`,
  then answer with `kovan send`.
- `wait` can take a long time. Run it in the background, one per VM,
  and do other work meanwhile. It keeps going through network drops,
  such as a sleeping laptop. It fails only if the tab or VM is gone.
- Always `send` through kovan, never `rex send`. Pasting through kovan
  keeps a multi-line message whole; raw newlines would submit it early.
- Check results on GitHub, not on the screen: `gh pr list --head BRANCH`.

## Backlog loop

1. List open items: `grep -H --exclude=README.md '^status:' docs/backlog/*.md`.
   Skip items claimed on any pushed branch (see `docs/backlog/README.md`).
2. For each item, start a VM with a self-contained task:

   ```sh
   kovan run item-14-ignore-reporting claude - <<'EOF'
   Do backlog item docs/backlog/14-ignore-reporting.md.
   Follow docs/backlog/README.md: branch backlog/14-ignore-reporting from
   origin/main; first commit sets status: in-progress (assignee: the VM
   name) and push it. Write tests first; follow AGENTS.md. Last commit
   sets status: done. make ci must pass. Open a PR with gh pr create, do
   not merge it. End by printing the PR URL.
   EOF
   ```

   `run` reads the task from stdin when TASK is `-`, as `send` does.
3. `kovan wait NAME` for each, in the background.
4. When one returns, look: `gh pr list --head backlog/ITEM`, and
   `kovan screen NAME` if there is no PR. Send what is missing:
   `kovan send NAME "make ci fails on lint; fix it and push"`. Wait again.
5. Report each PR URL to the user. Leave the VM up until the user is
   done with the PR (review follow-ups go through `kovan send`), then
   `kovan rm NAME`.

VMs cost money and boxd has few machine slots. Start at most as many as
the user asked for, and `kovan rm` the ones you are done with.
