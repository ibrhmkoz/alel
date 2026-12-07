# A single-package run lists one ignored line once per mutant on it

- **From:** agy design review of ADR-0016, 2026-12-07.
- **Evidence:** The package run appends one `matrix.Ignored` per ignored mutant. `Matrix.Append` dedupes in a multi-package run, so only a direct single-package caller sees duplicates.
- **Concern:** Fix: dedupe by (path, line) where they are added, once `mutate.Runner.Package` is public.
