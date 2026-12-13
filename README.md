# alel

Mutation testing for Go. `alel` makes small changes to your code (`>` to `>=`, `&&` to `||`, deleting a line, `return err` to `return nil`) and runs your tests. If tests still pass, you have a test gap.

Output shows each gap as a diff, not a score:

```
$ alel ./pkg/assert ./pkg/unidiff ./pkg/adequacy ./pkg/ndjson
survived  pkg/assert/assert.go:112  COR  (17 tests pass with it)
  -		if strings.TrimSpace(l) == "" {
  +		if false {

survived  pkg/assert/assert.go:113  SDL  (17 tests pass with it)
  -			lines[i] = ""
  +			(deleted)

114 mutants (of 323 candidates; use -all for all): 105 killed, 5 survived, 0 not covered, 4 timed out, 0 did not build
in 8.7s
```

In the gap above, deleting `lines[i] = ""` in `dedent` passed every test. No test passes a whitespace-only blank line to `dedent`.

## Install

Requires Go 1.27 or later on your machine to build and run tests.

```sh
# Homebrew (macOS, Linux)
brew install ibrhmkoz/tap/alel

# Go
go install github.com/ibrhmkoz/alel/cmd/alel@latest

# Agent skill only (Claude Code, Antigravity, Cursor, Codex — install the CLI above too)
npx skills add ibrhmkoz/alel
```

Prebuilt binaries for macOS, Linux, and Windows are on [Releases](https://github.com/ibrhmkoz/alel/releases). Run `alel -version` to verify.

## Usage

| Command | What it does |
|---|---|
| `alel ./...` | Test every package, one mutant per line |
| `alel -diff main ./...` | Only mutate lines changed since `main` (includes uncommitted edits and untracked `.go` files) |
| `alel -all ./...` | Run every mutant on a line, not just one. A default pass can leave survivors `-all` finds on the same line; the summary reads `46 mutants (of 94 candidates; use -all for all)` |
| `alel -arid ./...` | Include logging, metrics, capacity hints, `func main`, and ignored lines |
| `alel -strict ./...` | Exit 1 if any mutant survives or is not covered (for CI) |
| `alel -json ./...` | Print one JSON object per mutant, all verdicts included |
| `alel -github ./...` | Also print a GitHub Actions warning on each survived, not covered, or timed-out mutant's line |
| `alel -no-cache ./...` | Skip reading and writing the verdict cache |
| `alel -j 4 -v ./...` | Run 4 mutants in parallel (default: CPU count), log progress to stderr |

**Verdicts:**
- **killed:** a test failed (good)
- **survived:** all tests passed (test gap)
- **not covered:** no test reached the function
- **timeout:** test ran longer than 3× normal time + 100 ms (not a kill, but `-strict` passes it)
- **build error:** mutated code failed to compile

Skip a line with `//alel:ignore` at the end of the line or on the line above.

## Benchmarks

Tested on 61 real bug fixes from Go projects. Each tool ran on the fixed code with the old tests that missed the bug (`-j 8`, same machine). A tool "finds" a bug if a mutant survives on a line the fix touched.

| Tool | Bugs found | Survivors per bug | Time (s) |
|---|---|---|---|
| `alel` | 43 / 61 | 2.2 | 181 |
| `alel -all` | 48 / 61 | 6.2 | 384 |
| Gremlins 0.6.0 | 26 / 61 | 1.2 | 1349 |
| Gremlins (all ops) | 21 / 61 | 1.2 | 1445 |

Across 8 Go libraries, `alel` ran 1.6× to 14× faster than Gremlins. `go-mutesting` builds one mutant at a time (86s vs 1s on `shlex`). Full details are in [ROADMAP.md](ROADMAP.md).

## How it works

Defaults come from measurements on 10 libraries and 3 services (`uv run marimo run docs/measurements.py` opens [`docs/measurements.py`](docs/measurements.py)).

- **5 operators:** relational (`ROR`), boolean/if (`COR`), math (`AOR`), statement deletion (`SDL`), and error handling (`ERR`).
- **One build per package:** All mutants compile into one test binary, toggled at runtime via the `ALEL` env var. Build time across the test suite dropped from 47 min to 0.9 min.
- **Targeted tests:** A baseline run tracks which tests reach a function and change a mutant's value. Only those tests run, fastest first, stopping at the first kill.
- **One mutant per line:** Picks the mutant fewest tests affect (or an unreached one). Finds more bugs with less noise than running every mutant.
- **Noise skipped:** Ignores equivalent mutants (`len(s) == 0` → `<= 0`, `i != 0` → `i > 0` on a `range` index, `u > 0` on unsigned `u`) and arid code (logging, metrics, tracing, capacity hints, the body of `func main`, `//alel:ignore`).
- **Flake check:** A kill counts only if the test passes on original code and fails twice on the mutant.
- **Build repair:** Adds `_ = x` when deleting a line leaves an unused variable. Cut build errors from 249 to 20.

## Project layout

`pkg/` holds reusable packages. `internal/` is `alel` itself.

| Package | Role |
|---|---|
| `pkg/gotest` | Builds and runs Go test binaries with timeouts and clean teardown |
| `pkg/adequacy` | Computes dominator mutants, scores, and bug links over kill matrices |
| `pkg/arid` | Finds the spans of a Go file no one writes a test for: logging, metrics, tracing, capacity hints |
| `pkg/baseline` | Finds which tests are stable, how long they take, and what they reach (`Measure`, `MeasureAll`) |
| `pkg/filecache` | Keeps JSON values on disk, one file per key, written atomically (`Store`) |
| `pkg/fingerprint` | Hashes a package's files, embeds, `testdata/`, and deps for caching |
| `pkg/kill` | Finds which tests kill one mutant in one test binary (`Runner.Tests`, `Outcome.Settle`) |
| `pkg/matrix` | The kill matrix as data: three tables, verdicts, merging, and ndjson I/O (`Read`) |
| `pkg/mutant` | Finds mutants (`Find`) and tags equivalent and arid ones |
| `pkg/orphan` | Finds the variables and imports that removing a piece of code would leave unused |
| `pkg/overlay` | Writes the files `go build -overlay` reads, to build with some files replaced |
| `pkg/replay` | Keeps a package's mutant verdicts between runs and plans which still hold (`Store`, `Plan`) |
| `pkg/schemata` | Builds many mutants into one source file (`Embed`), emits the runtime, and reads reach |
| `pkg/schemata/build` | Compiles a schema test binary, dropping mutants the compiler rejects (`Schema`) |
| `pkg/assert` | Text comparison helpers with readable diffs |
| `internal/alel` | Runs mutation testing with `alel`'s choices (`Run`, `Explain`, `Passed`) |
| `pkg/mutate` | Runs mutation testing on one loaded Go package (`Runner.Package`) or on many, merged into one matrix (`Runner.Run`) |
| `cmd/alel` | CLI |
| `cmd/bench` | Scores `alel` builds (see [ROADMAP.md](ROADMAP.md)) |
| `cmd/killmatrix`, `cmd/simulate`, `cmd/faults` | Measurement tools behind `docs/` |
| `tool/*` | The repo's own commands, one `package main` each; run directly with `go run ./tool/NAME` |

## Development

[mise](https://mise.jdx.dev/) pins the toolchain (Go, golangci-lint, goreleaser, uv, Python) in [`mise.toml`](mise.toml), with checksums in [`mise.lock`](mise.lock). Local work, GitHub Actions and dev VMs all install the same versions.

```sh
mise trust && mise install   # once per clone
make ci                      # vet, golangci-lint, tests, then alel on the diff vs main
# Real Rex and boxd. -p 1: each package makes a VM, and a no-payment org has two slots.
REX_E2E=1 BOXD_E2E=1 PETEK_E2E=1 KOVAN_E2E=1 go test -count=1 -race -p 1 ./pkg/rex ./pkg/boxd ./pkg/petek ./pkg/kovan
PETEK_LOAD=1 go test -count=1 -race -timeout 40m -run 'TestLoad$' -v ./pkg/petek   # petek under load, on real VMs
AA_REQUIRE_UV=1 go test -count=1 -run TestAANoiseTable ./cmd/bench                  # the DuckDB scripts in docs/
uv run marimo run docs/measurements.py   # the marimo notebook in docs/
```

The repo holds no shell scripts. Each `make` rule runs one Go command under [`tool/`](tool/), and `make ci` fails if a shell script or a thicker rule appears (`internal/repolint`).

Run `make` from a shell with `mise activate`, or prefix it with `mise exec --`. Go's build cache is keyed by GOROOT, so switching between mise's Go and another install (like Homebrew's) rebuilds everything: `make ci` goes from ~1s to ~18s.

To bump a tool, edit `mise.toml`, run `mise lock`, and commit both files.

For a throwaway VM per feature (base snapshot → feature VM → PR → delete), see [`docs/devbox.md`](docs/devbox.md); `go run ./tool/devbox refresh` makes the base snapshot.

## Dataset

[`docs/`](docs/) contains the raw benchmark data: full kill matrices for 10 libraries, verdicts for 3 services, 79 real bugs, and 92 hand-labelled survivors. See [`docs/DATA.md`](docs/DATA.md) for the schema.

## Limits

- **Go version:** Requires Go 1.27+. Modules older than Go 1.21 get a `1.21` build tag on mutated files to keep old loop semantics.
- **Single-build fallback:** Packages that `os` or `strconv` depend on, plus `const` and array-size mutants, build one mutant at a time.
- **Cache:** Verdicts are cached in `os.UserCacheDir()/alel`. Keys include Go version/OS/arch, flags, package files, `//go:embed`, `testdata/`, tests, and non-stdlib deps. Env vars, external services (like databases), and files outside `testdata/` are not tracked. Pass `-no-cache` when those matter.

## License

Code: [MIT](LICENSE). Data in `docs/`: [CC BY 4.0](docs/LICENSE-DATA) (upstream licenses in [`docs/licenses/`](docs/licenses)).

Open work is tracked in [ROADMAP.md](ROADMAP.md).
