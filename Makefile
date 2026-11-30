.PHONY: ci check lint vet golangci test mutate measurements next-version snapshot vm vm-rm vm-ls vm-refresh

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
BASE ?= main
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

# boxd dev VMs, one per feature, made from the $(VM_BASE) snapshot; see
# docs/devbox.md. Rex reaches each as host NAME.boxd, from any device.
VM_BASE ?= allele-base
VM_TTL ?= 7d
NAME ?=
need_name = @test -n "$(NAME)" || { echo "usage: make $@ NAME=feat-xyz"; exit 2; }
# On a terminal `boxd machine new` asks "Connect to ... now?" and waits; </dev/null skips it.
# boxd writes a new VM's ssh alias a moment after creating it.
wait_ssh = @for i in $$(seq 30); do ssh -o BatchMode=yes -o ConnectTimeout=5 $(1).boxd true 2>/dev/null && exit 0; sleep 2; done; \
	echo "$(1).boxd: no ssh after 60s"; exit 1
has_vm = boxd machine list | awk '{print $$1}' | grep -qx $(1)

# Idempotent: on a VM that already runs, it only adds what is missing and
# opens another tab. Run from Rex, the tab is an ssh shell in ~/allele (the
# Rex app can't be told to show the VM's session); the session waits for
# other devices. Without rex on PATH, the Rex steps are skipped.
vm:
	$(need_name)
	@if $(call has_vm,$(NAME)); then echo "$(NAME): already runs"; \
	else set -x; boxd machine new $(NAME) --from-snapshot $(VM_BASE) --delete-after $(VM_TTL) </dev/null; fi
	$(call wait_ssh,$(NAME))
	@command -v rex >/dev/null || { echo "rex not on PATH: skipped Rex host, session and tab; run: boxd connect $(NAME)"; exit 0; }; \
	rex hosts list | awk '{print $$1}' | grep -qx $(NAME).boxd || rex hosts add $(NAME).boxd ssh://$(NAME).boxd; \
	rex -S $(NAME).boxd session ls | awk '{print $$1}' | grep -qx $(NAME) || rex -S $(NAME).boxd new $(NAME) -c /home/boxd/allele >/dev/null; \
	if [ -n "$$REX_BLOCK" ]; then rex window new $(NAME) -- ssh -t $(NAME).boxd 'cd ~/allele && exec bash -l' >/dev/null; \
	else echo "Rex session $(NAME) waits on host $(NAME).boxd; or run: boxd connect $(NAME)"; fi

# Removing a VM that is already gone succeeds.
vm-rm:
	$(need_name)
	@if $(call has_vm,$(NAME)); then boxd machine rm -y $(NAME); else echo "$(NAME): no such VM"; fi
	@command -v rex >/dev/null || { echo "rex not on PATH: skipped removing Rex host $(NAME).boxd"; exit 0; }; \
	! rex hosts list | awk '{print $$1}' | grep -qx $(NAME).boxd || rex hosts remove $(NAME).boxd

vm-ls:
	@boxd machine list && echo && boxd snapshots list

# Brings the snapshot up to date with main: a base VM from it, the
# bootstrap rerun there, a new snapshot version, then the VM goes. The
# 1h TTL cleans up after a run that fails halfway.
vm-refresh:
	@! $(call has_vm,$(VM_BASE)) || { echo "$(VM_BASE) already runs; make vm-rm NAME=$(VM_BASE) first"; exit 1; }
	boxd machine new $(VM_BASE) --from-snapshot $(VM_BASE) --delete-after 1h </dev/null
	$(call wait_ssh,$(VM_BASE))
	ssh $(VM_BASE).boxd 'bash -lc "cd ~/allele && git pull -q --ff-only && scripts/devbox-bootstrap.sh"'
	boxd snapshots save $(VM_BASE) $(VM_BASE)
	boxd machine rm -y $(VM_BASE)
