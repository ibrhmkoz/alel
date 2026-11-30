.PHONY: ci check lint vet golangci test mutate measurements next-version snapshot vm vm-agent vm-rm vm-ls vm-refresh

# Make 4 keeps each parallel job's output together; macOS ships 3.81.
SYNC := $(if $(filter 4.% 5.%,$(MAKE_VERSION)),--output-sync=target)
PAR := $(MAKE) --no-print-directory -j $(SYNC)

# The checks run side by side; mutate runs after them, alone: a kill
# counts only if it repeats within time limits, which other jobs' load
# can break.
ci:
	@$(PAR) check
	@$(MAKE) --no-print-directory mutate

check: vet golangci test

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

# allele on itself: the lines changed since BASE; fails when a mutant
# survives or no test reaches it.
# The branch point with origin/main, not the local main ref: a stale
# main (as on a VM made from an old snapshot) made the diff take in
# every PR merged since, and the step ran minutes instead of a second.
BASE ?= $(shell git merge-base HEAD origin/main 2>/dev/null || echo main)
FLAGS ?=
mutate:
	go run ./cmd/allele $(FLAGS) -strict -diff $(BASE) ./...

measurements:
	uv run marimo run docs/measurements.py

# The tag the next release takes, or nothing; see internal/nextversion.
next-version:
	@go run ./internal/nextversion

# The release archives and Homebrew cask, built into dist/, not published.
snapshot:
	goreleaser release --snapshot --clean

# boxd dev VMs, one per feature; scripts/devbox holds the logic and
# docs/devbox.md the flow.
VM_BASE ?= allele-base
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
