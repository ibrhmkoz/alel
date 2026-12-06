Mutants that make a comparison constant (`mutant.Mutant.Always`), for the
ROADMAP entry on a "redundant?" hint.

- `always.ndjson`: every such mutant `mutant.Find` gives on the 13 pinned
  corpus repositories (built with Go 1.27, `GOTOOLCHAIN=local`), with the
  text of its line. `file` is the base name, as in `docs/data/`.
- `sample.ndjson`: 16 of the 66 surviving `if` lines, read in context by
  hand. `label` is `redundant` (deleting the condition keeps behaviour),
  `gap` (a test is missing) or `unclear`. One reader, no second rater.
- `python3 docs/constant_condition.py` joins them with `docs/data/` and
  prints the counts.
