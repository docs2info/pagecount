// Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

package compare

// stats_test.go checks Wilson and McNemar against values computed by hand from their formulas, and
// VoteWithout against a small table.

import (
	"math"
	"strings"
	"testing"
)

func TestWilson(t *testing.T) {
	for _, c := range []struct {
		k, n   int
		lo, hi float64
	}{
		{0, 200, 0, 0.018845},           // z²/(n+z²)
		{200, 200, 0.981155, 1},         // mirror of 0 of 200
		{940, 1000, 0.923529, 0.953104}, // the S20 example: 92.4% to 95.3%
		{6, 245, 0.011257, 0.052421},
		{0, 0, 0, 1},
		{3, 2, 0, 1},
	} {
		lo, hi := Wilson(c.k, c.n)
		if math.Abs(lo-c.lo) > 5e-5 || math.Abs(hi-c.hi) > 5e-4 {
			t.Errorf("Wilson(%d, %d) = %.6f, %.6f; want %.6f, %.6f", c.k, c.n, lo, hi, c.lo, c.hi)
		}
	}
}

func TestMcNemar(t *testing.T) {
	for _, c := range []struct {
		b, c int
		p    float64
	}{
		{0, 0, 1},
		{1, 0, 1},            // 2 × ½
		{5, 0, 0.0625},       // 2 × 1/32
		{0, 6, 0.03125},      // 2 × 1/64
		{31, 12, 0.0055},     // the S20 example: p < 0.01
		{3, 3, 1},            // capped
		{10, 2, 0.038574219}, // 2 × 79/4096
		{-1, 2, 1},
	} {
		if p := McNemar(c.b, c.c); math.Abs(p-c.p) > 5e-4 {
			t.Errorf("McNemar(%d, %d) = %.6f, want %.6f", c.b, c.c, p, c.p)
		}
	}
}

func TestVoteWithout(t *testing.T) {
	tb, err := ReadTable(strings.NewReader("file\tsha256\ttool\tversion\tresult\n" +
		"a\tx\tpagecount\tv\t3\na\tx\tp\tv\t3\na\tx\tq\tv\t4\na\tx\tr\tv\t4\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		exclude []string
		policy  string
	}{
		{[]string{"pagecount"}, "4"},
		{[]string{"pagecount", "q"}, Refused}, // 3:1 4:1 tie
		{nil, Refused},                        // 3:2 4:2 tie
		{[]string{"q", "r"}, "3"},
	} {
		if p, _, _ := tb.VoteWithout("a", c.exclude...); p != c.policy {
			t.Errorf("VoteWithout(a, %q) = %s, want %s", c.exclude, p, c.policy)
		}
	}
}
