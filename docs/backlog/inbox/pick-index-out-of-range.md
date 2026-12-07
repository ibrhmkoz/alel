# A Pick that returns an out-of-range index panics

- **From:** agy design review of ADR-0016, 2026-12-07.
- **Evidence:** `picks` indexes `cs[pick(cs)]` with no check.
- **Concern:** A buggy Pick crashes the whole run. Fix: clamp to 0, with a test.
