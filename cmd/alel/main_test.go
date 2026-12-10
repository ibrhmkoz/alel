package main

import "testing"

func TestOutputOf(t *testing.T) {
	for _, tc := range []struct {
		json, github, summary bool
		want                  string
	}{
		{false, false, false, "report"},
		{true, false, false, "json"},
		{false, true, false, "github"},
		{false, false, true, "summary"},
		{true, true, false, "error: -json, -github and -summary cannot be used together"},
		{true, false, true, "error: -json, -github and -summary cannot be used together"},
		{false, true, true, "error: -json, -github and -summary cannot be used together"},
	} {
		got, err := outputOf(tc.json, tc.github, tc.summary)
		s := got.String()
		if err != nil {
			s = "error: " + err.Error()
		}
		if s != tc.want {
			t.Errorf("outputOf(json=%v, github=%v, summary=%v) = %s, want %s", tc.json, tc.github, tc.summary, s, tc.want)
		}
	}
}
