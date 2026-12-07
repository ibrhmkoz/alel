package main

import "testing"

func TestOutputOf(t *testing.T) {
	for _, tc := range []struct {
		json, github bool
		want         string
	}{
		{false, false, "report"},
		{true, false, "json"},
		{false, true, "github"},
		{true, true, "error: -json and -github cannot be used together"},
	} {
		got, err := outputOf(tc.json, tc.github)
		s := got.String()
		if err != nil {
			s = "error: " + err.Error()
		}
		if s != tc.want {
			t.Errorf("outputOf(json=%v, github=%v) = %s, want %s", tc.json, tc.github, s, tc.want)
		}
	}
}
