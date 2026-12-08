# kovan commands take 10 to 20 seconds

- **From:** orchestrator, 2026-12-08, while testing PR #113.
- **Evidence:** against one running VM, from a laptop: `kovan read` 0.8 s,
  `kovan screen` 10.6 s, `kovan send` 15.3 s, `kovan wait` on a finished
  reply 11.5 s (main at f2f6da1). PR #113 adds about 4.5 s to `send`.
  `read` is one ssh call. The others first find the tab through Rex.
- **Concern:** an orchestrator that sends three follow-ups spends a
  minute on overhead. In a test, three sends took longer than Claude
  took to write a 1000-word story, so none of them queued. Look where
  the 10 s of finding a tab goes before changing anything.
