.PHONY: aa ci check samecode commentlint lint vet golangci test mutate bench e2e load measurements next-version snapshot vm vm-agent vm-rm vm-ls vm-refresh

# Make 4 keeps each parallel job's output together; macOS ships 3.81.
SYNC := $(if $(filter 4.% 5.%,$(MAKE_VERSION)),--output-sync=target)
PAR := $(MAKE) --no-print-directory -j $(SYNC)

# The checks run side by side; mutate runs after them, alone: a kill
# counts only if it repeats within time limits, which other jobs' load
# can break.
ci:
	@$(PAR) check
	@$(MAKE) --no-print-directory mutate

check: vet golangci commentlint test

# Comment shape rules of ADR-0017.
commentlint:
	go run ./internal/commentlint cmd internal pkg scripts

# After a comment-only change: fails if code, a //go: line, a build tag or
# the place of an //alel:ignore differs from BASE.
samecode:
	go run ./scripts/samecode $(BASE)

lint:
	@$(PAR) vet golangci

vet:
	go vet ./...

golangci:
	golangci-lint run ./...

# Go's test cache keys on every env var a test reads, and ours read PATH
# (os/exec; x/tools runs a bare "go") and GODEBUG. Shells disagree on
# both: mise shims vs `mise activate`, and Rex sets an empty GODEBUG.
# Tests run in a fixed environment instead, so results carry across
# shells and from a boxd snapshot to its VMs.
test:
	@go env GOROOT GOCACHE GOMODCACHE GOPATH | { read -r goroot; read -r gocache; read -r gomodcache; read -r gopath; \
	set -x; exec env -i HOME="$$HOME" TMPDIR="$${TMPDIR:-/tmp}" \
		PATH="$$goroot/bin:$$(dirname "$$(command -v git)"):/usr/bin:/bin" \
		GOCACHE="$$gocache" GOMODCACHE="$$gomodcache" GOPATH="$$gopath" GOTOOLCHAIN=local \
		ASSERT_COLOR=1 "$$goroot/bin/go" test ./...; }

# alel on itself: the lines changed since BASE; fails when a mutant
# survives or no test reaches it.
# The branch point with origin/main, not the local main ref: a stale
# main (as on a VM made from an old snapshot) made the diff take in
# every PR merged since, and the step ran minutes instead of a second.
BASE ?= $(shell git merge-base HEAD origin/main 2>/dev/null || echo main)
FLAGS ?=
JUDGE ?= $(BASE)
BENCH_OUT ?=
BENCH_FLAGS ?=
NOISE ?=
# pkg/rex, pkg/boxd, pkg/petek and pkg/kovan are tested against the real
# Rex and boxd (make e2e), which a run per mutant can't afford: boxd
# makes a VM. pkg/petek/history is not: it reads only a history. cmd/kovan is out
# too: a mutant of its dispatch (len(args) == 1 to >= 1) turns a usage
# test like "up a b" into a real "up a", which makes a VM.
MUTATE_PKGS = $(shell go list ./... | grep -v -e /pkg/rex$$ -e /pkg/boxd$$ -e /pkg/petek$$ -e /pkg/kovan$$ -e /cmd/kovan$$)
mutate:
	go run ./cmd/alel $(FLAGS) -strict -diff $(BASE) $(MUTATE_PKGS)

# M (ROADMAP, "The metric") of BASE and of HEAD, run in turns on the
# corpus: about ten minutes. Clones the corpus into CORPUS_CACHE if it is
# missing. Prints both, the delta and the noise band. scripts/bench exits 3
# when HEAD is worse beyond NOISE and 4 when it changes the judge; make
# reports any failure as 2, so CI runs the script.
# BENCH_OUT keeps the rows as ndjson; BENCH_FLAGS goes to cmd/bench.
bench:
	@BASE=$(BASE) JUDGE=$(JUDGE) NOISE=$(NOISE) BENCH_OUT=$(BENCH_OUT) BENCH_FLAGS='$(BENCH_FLAGS)' scripts/bench

# pkg/rex against this machine's Rex (a session for a few seconds), and
# pkg/boxd, pkg/petek and pkg/kovan against real VMs from the alel-base
# snapshot. The packages run one at a time (-p 1): each makes a VM, and
# a no-payment org has two machine slots. About five minutes, a few
# cents of credit and a short Claude Code turn (pkg/kovan); VMs are
# removed at the end.
e2e:
	REX_E2E=1 BOXD_E2E=1 PETEK_E2E=1 KOVAN_E2E=1 go test -count=1 -race -p 1 ./pkg/rex ./pkg/boxd ./pkg/petek ./pkg/kovan

# petek's commands from several workers at once, with faults, against
# real VMs load-a and load-b; the history is checked after. About ten
# minutes and both machine slots, so not beside make e2e.
load:
	PETEK_LOAD=1 go test -count=1 -race -timeout 40m -run 'TestLoad$$' -v ./pkg/petek

# The scripts under docs/ that read data with DuckDB (docs/aa_noise.py,
# docs/the_metric.py), against their tests. make ci skips them: it has no uv.
aa:
	AA_REQUIRE_UV=1 go test -count=1 -run 'TestAANoiseTable|TestMetricMarginUsesMeasuredTimeNoise' ./cmd/bench

measurements:
	uv run marimo run docs/measurements.py

# The papers behind the metric (docs/papers/README.md). Only the CC ones
# are committed; the rest are downloaded and ignored by git.
papers:
	docs/papers/fetch.sh

# The tag the next release takes, or nothing; see internal/release.
next-version:
	@go run ./internal/release

# The release archives and Homebrew cask, built into dist/, not published.
snapshot:
	goreleaser release --snapshot --clean

# boxd dev VMs, one per feature; scripts/devbox holds the logic and
# docs/devbox.md the flow.
VM_BASE ?= alel-base
VM_TTL ?= 7d
DEVBOX = @VM_BASE=$(VM_BASE) VM_TTL=$(VM_TTL) scripts/devbox

vm:
	$(DEVBOX) new $(NAME)

# TASK reaches the recipe untouched: $(value) stops make expanding its
# $ and $(...), and the environment stops the shell running its
# backticks, as it would with TASK spliced into the recipe.
VM_TASK := $(value TASK)
export VM_TASK
unexport TASK
vm-agent:
	$(DEVBOX) agent $(NAME) $(or $(AGENT),claude) "$$VM_TASK"

vm-rm:
	$(DEVBOX) rm $(NAME)

vm-ls:
	$(DEVBOX) ls

vm-refresh:
	$(DEVBOX) refresh
