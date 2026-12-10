# Each rule runs one tool under tool/. The tool's doc comment says what it
# does and which variables it reads. make passes command-line variables,
# such as BASE=main or NAME=feat-xyz, to the tool as environment variables.
# tool/repolint keeps this file thin, and the repo free of shell scripts.

.PHONY: ci check lint vet golangci commentlint test mutate samecode e2e load aa bench measurements papers next-version snapshot vm vm-agent vm-rm vm-ls vm-refresh vm-bootstrap

# The checks side by side, then mutate alone.
ci:
	go run ./tool/ci

check:
	go run ./tool/ci check

lint:
	go run ./tool/ci lint

vet:
	go run ./tool/ci vet

golangci:
	go run ./tool/ci golangci

commentlint:
	go run ./tool/ci commentlint

test:
	go run ./tool/ci test

# alel on the lines changed since BASE. FLAGS adds alel flags.
mutate:
	go run ./tool/ci mutate

# After a comment-only change: fails if code differs from BASE.
samecode:
	go run ./tool/samecode

# Real Rex and boxd VMs: about five minutes and a few cents of credit.
e2e:
	go run ./tool/ci e2e

# Real VMs load-a and load-b: about ten minutes. Not beside make e2e.
load:
	go run ./tool/ci load

# The DuckDB scripts under docs/ against their tests. Needs uv.
aa:
	go run ./tool/ci aa

# M of BASE and of HEAD on the corpus: about ten minutes.
bench:
	go run ./tool/bench

measurements:
	go run ./tool/measurements

papers:
	go run ./tool/papers

next-version:
	@go run ./tool/release

snapshot:
	go run ./tool/snapshot

# boxd dev VMs, one per feature: docs/devbox.md.
vm:
	go run ./tool/devbox new $(NAME)

vm-agent:
	go run ./tool/devbox agent $(NAME) $(AGENT)

vm-rm:
	go run ./tool/devbox rm $(NAME)

vm-ls:
	go run ./tool/devbox ls

vm-refresh:
	go run ./tool/devbox refresh

vm-bootstrap:
	go run ./tool/devbox bootstrap $(NAME)
