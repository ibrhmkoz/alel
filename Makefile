# Each rule runs one tool under tool/. The tool's doc comment says what it
# does and which variables it reads. make passes command-line variables,
# such as BASE=main or FLAGS=-v, to the tool as environment variables.
# internal/repolint, run by make ci, keeps this file thin, and the repo free of shell scripts.

.PHONY: ci

# The checks side by side, then mutate alone.
ci:
	go run ./tool/ci
