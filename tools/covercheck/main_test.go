package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, profile, want string
	}{
		{"exact_overall_floor", "mode: atomic\nx/a.go:1.1,2.1 8 1\nx/a.go:3.1,4.1 2 0\n", ""},
		{"below_overall", "mode: count\nx/a.go:1.1,2.1 79 1\nx/b.go:1.1,2.1 21 0\n", "below 80%"},
		{"exact_critical_floor", "mode: set\ninferroute/internal/auth/a.go:1.1,2.1 9 1\ninferroute/internal/auth/a.go:3.1,4.1 1 0\n", ""},
		{"critical_hidden_by_total", "mode: atomic\nx/a.go:1.1,2.1 100 1\ninferroute/internal/provider/demo/a.go:1.1,2.1 1 0\n", "provider/demo is below 90%"},
		{"similar_name_not_critical", "mode: atomic\nx/a.go:1.1,2.1 100 1\ninferroute/internal/authentic/a.go:1.1,2.1 1 0\n", ""},
		{"empty", "", "coverage mode"},
		{"unknown_mode", "mode: bogus\n", "coverage mode"},
		{"no_statements", "mode: atomic\nx/a.go:1.1,2.1 0 0\n", "no statements"},
		{"bad_block", "mode: atomic\nbad\n", "malformed"},
		{"missing_location", "mode: atomic\nx/a.go 1 1\n", "malformed"},
		{"bad_statements", "mode: atomic\nx/a.go:1.1,2.1 nope 1\n", "statement count"},
		{"negative_statements", "mode: atomic\nx/a.go:1.1,2.1 -1 1\n", "statement count"},
		{"bad_hits", "mode: atomic\nx/a.go:1.1,2.1 1 nope\n", "execution count"},
		{"negative_hits", "mode: atomic\nx/a.go:1.1,2.1 1 -1\n", "execution count"},
		{"oversized_line", "mode: atomic\n" + strings.Repeat("x", 70000), "read profile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			err := check(strings.NewReader(tc.profile), &out)
			if tc.want == "" {
				if err != nil || !strings.Contains(out.String(), "coverage:") {
					t.Fatalf("unexpected result: %v, %q", err, out.String())
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
