# The solo baseline recheck reuses its reach file

- **From:** agy design review of ADR-0016, 2026-12-07.
- **Evidence:** internal/mutate/pipeline/pipeline.go, the recheck under Workers > 1 passes the same `pkg.reachN` path the parallel run wrote. The runtime appends to it.
- **Concern:** The reach of a failed parallel run mixes into the recheck. Fix: delete the file before the recheck, with a test where the first run reaches a site and the recheck does not.
