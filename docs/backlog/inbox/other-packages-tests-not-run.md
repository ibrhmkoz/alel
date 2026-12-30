# alel: nothing says that only the package's own tests run

- **From:** Claude, 2026-12-30, cleaning up survivors in `duckgen`.
- **Evidence:** `gocode/gocode.go:289`, deleting
  `err = w.structType(learned, name, prefix, inJSON)`, survived with 66 tests
  passing. By hand, `go test ./gocode` passes and `go test .` fails: the root
  package builds on `gocode`, and its `TestGenerate` catches the change. Only
  ADR-0012 says that alel runs a package's own tests. The README, the skill and
  the report do not.
- **Concern:** I read "survived" as "no test in this repo notices". Running the
  tests of every importer would be slow, and a package that tests itself is a
  good rule. So keep it, and say it: one line in the README and in the skill.
