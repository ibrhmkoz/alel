# alel: one untested error path is listed twice

- **From:** Claude, 2026-12-30, cleaning up survivors in `duckgen`.
- **Evidence:** the condition and the body of the same `if` are two entries:

  ```text
  survived  gocode/gocode.go:55  COR  (error path: needs a test where the call fails)
  -	if err != nil {
  +	if false {

  survived  gocode/gocode.go:56  ERR  (error path: needs a test where the call fails)
  -		return nil, fmt.Errorf("generated code does not format: %w", err)
  +		return nil, nil
  ```

  One test closes both. With `-all`, 36 such pairs made 72 of 151 survivors.
  Default mode had 3 pairs in 53 survivors.
- **Concern:** the list looks twice as long as the work. Print the pair as one
  entry when both survive and the body is only that line. Keep both in `-json`
  and in the counts. This is only about the report, not about which mutants run.
