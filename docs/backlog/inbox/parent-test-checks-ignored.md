# alel: a check outside the subtests never kills a mutant

- **From:** Claude, 2026-12-30, cleaning up survivors in `duckgen`.
- **Evidence:** a test that calls `t.Run` can also check something after the
  loop. `go test` fails on the mutant, but alel says it survived. Same result
  with 0.5.106 and main at b6bb274:

  ```go
  func Parse(text string) (string, error) {
  	if text == "" { // mutant: if false
  		return "", errors.New("empty price")
  	}
  	return text + " TL", nil
  }

  func TestParse(t *testing.T) {
  	for _, text := range []string{"120", "45"} {
  		t.Run(text, func(t *testing.T) {
  			if got, err := price.Parse(text); err != nil || got != text+" TL" {
  				t.Errorf("got %s, %v", got, err)
  			}
  		})
  	}
  	if _, err := price.Parse(""); err == nil {
  		t.Error("want an error for an empty price")
  	}
  }
  ```

  ```text
  survived  price.go:7  COR  (2 tests pass with it: TestParse (2 cases))
  ```

  By hand, `if false` gives `--- FAIL: TestParse`, `want an error for an
  empty price`. `-explain price.go:7` lists only `TestParse/120` and
  `TestParse/45`.
- **Concern:** this is a false survivor. The reader looks for a missing test
  that is already there. Only leaf tests get a verdict (`statusOf` in
  `pkg/kill/kill.go`). When every leaf passes and the parent fails, the parent's
  own body failed. That should count as a kill, confirmed like any other. The
  parent needs its own place in the baseline too, or a parent that always fails
  would kill everything. In `duckgen` it hid the test of
  `if len(paths) == 0 { return ..."has no .sql files" }`: three survivors.
