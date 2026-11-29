package main

import (
	"flag"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/pkg/assert"
)

func TestUsage(t *testing.T) {
	fs := flag.NewFlagSet("allele", flag.ContinueOnError)
	fs.Bool("strict", false, "exit 1 when a mutant survives or is not covered")
	var b strings.Builder
	usage(&b, fs)
	assert.EqualText(t, b.String(), `
		usage: allele [flags] [packages]   (packages default to ./...)

		  -strict
		    	exit 1 when a mutant survives or is not covered

		Operators:
		  ROR  relational: > becomes <, <=, >=, == or !=
		  COR  conditions: && and || swap, an if condition becomes true or false
		  AOR  arithmetic: - becomes +, *, / or %
		  SDL  deletes a statement
		  ERR  errors: err != nil flips, a returned error becomes nil

		Not mutated: _test.go files, generated files (// Code generated ... DO NOT EDIT.),
		equivalent mutants allele recognizes, and, without -arid, logging, metrics,
		tracing, capacity hints and lines marked //allele:ignore.
	`)
}
