# runMutant reads the source file again

- **From:** agy design review of ADR-0016, 2026-12-07.
- **Evidence:** `runMutant` calls os.ReadFile on the file, though the package run already read it for `mutant.Find`.
- **Concern:** If the file changes between the two reads, `found.Apply` cuts at stale byte offsets. Fix: pass the bytes Find saw.
