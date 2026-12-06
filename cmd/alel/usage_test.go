package main

import (
	"flag"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestUsage(t *testing.T) {
	fs := flag.NewFlagSet("alel", flag.ContinueOnError)
	fs.Bool("strict", false, "exit 1 when a mutant survives or is not covered")
	var b strings.Builder
	usage(&b, fs)
	assert.EqualText(t, b.String(), `
		usage: alel [flags] [packages]   (packages default to ./...)

		  -strict
		    	exit 1 when a mutant survives or is not covered

		Default mode keeps one mutant per line, the one a test is least likely to
		catch, so it can pass while -all still finds survivors on the same line.
		The summary says how many candidates the default left out.

		Operators:
		  ROR  relational: > becomes <, <=, >=, == or !=
		  COR  conditions: && and || swap, an if condition becomes true or false
		  AOR  arithmetic: - becomes +, *, / or %
		  SDL  deletes a statement
		  ERR  errors: err != nil flips, a returned error becomes nil

		Not mutated: _test.go files, generated files (// Code generated ... DO NOT EDIT.),
		equivalent mutants alel recognizes, and, without -arid, logging, metrics,
		tracing, capacity hints, the body of func main and lines marked //alel:ignore.

		Ignoring a line: write //alel:ignore <reason> at the end of the mutant's line,
		or alone on the line right above it. It covers that one line. The reason is
		free text for reviewers; alel does not parse it. -arid runs ignored lines again.
		  if d <= 0 { //alel:ignore fast path: time.NewTimer(0) does the same

		Timeouts: a test run that exceeds 3x its normal time + 100 ms is run again
		with 3x that limit. A mutant that times out both times is reported as
		timeout. It is not a kill, and -strict does not fail on it.
		-timeout-budget 30s caps the wall time spent on timed-out runs. Once they add
		up to it, a timeout is final: it is not run again, and the report says how
		many were not. A mutant that only stalled once can then read as timeout.
	`)
}
