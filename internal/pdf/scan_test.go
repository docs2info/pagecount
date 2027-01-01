// Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

package pdf

// scan_test.go pins findStartxref at the edges a mutation check found untested, including the
// 1024-byte window at the end of the file.

import (
	"bytes"
	"strings"
	"testing"
)

func TestFindStartxref(t *testing.T) {
	pad := func(n int) string { return strings.Repeat(" ", n) }
	for _, c := range []struct {
		in   string
		want int // -1 for an error
	}{
		{"startxref\n42\n%%EOF", 42},
		{"startxref 1\nstartxref 2\n%%EOF", 2},
		{"startxref 0", 0},
		{"startxref -1", -1},
		{"startxref x", -1},
		{"startxref", -1},
		{"", -1},
		// "startxref 7" ends exactly 1024 bytes before the end: still inside the window.
		{"startxref 7" + pad(1024-len("startxref 7")), 7},
		// One byte further back, "s" falls outside the window and only "tartxref" is in it.
		{"startxref 7" + pad(1025-len("startxref 7")), -1},
	} {
		got, err := findStartxref([]byte(c.in))
		if err != nil {
			got = -1
		}
		if got != c.want {
			t.Errorf("findStartxref(%q…) = %d, %v; want %d", c.in[:min(len(c.in), 24)], got, err,
				c.want)
		}
	}
	if _, err := findStartxref(bytes.Repeat([]byte("x"), 5000)); err == nil {
		t.Error("no startxref in 5000 bytes: no error")
	}
}
