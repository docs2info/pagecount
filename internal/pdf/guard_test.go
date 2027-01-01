// Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

package pdf

// guard_test.go covers the guards that stop CountPages looping or recursing without end on a
// hostile file: a /Prev chain that leads back to itself, an object whose /Length depends on
// itself, and arrays nested past maxDepth. A mutation check found that no other test fails when
// any of these guards is removed or moved by one.

import (
	"fmt"
	"strings"
	"testing"
)

func TestGuards(t *testing.T) {
	// The base, then an update whose /Prev names its own xref section.
	w := classicW(baseObjs(), "")
	w.obj(2, pagesNode("3 0 R 4 0 R", 2))
	self := w.Len()
	w.table([]xrow{{2, w.off[2], 0}}, fmt.Sprintf("<< /Size 6 /Root 1 0 R /Prev %d >>", self))
	prevLoop := w.Bytes()

	// Page 5 is a stream whose /Length is a reference to the stream itself.
	selfLength := variant(func(o map[int]string) {
		o[5] = "<< /Type /Page /Length 5 0 R >>\nstream\nxx\nendstream"
	})()

	// nested returns the base with page 3 holding an array nested depth levels deep.
	nested := func(depth int) []byte {
		return variant(func(o map[int]string) {
			o[3] = "<< /Type /Page /X " + strings.Repeat("[", depth) + strings.Repeat("]", depth) + " >>"
		})()
	}

	runDamaged(t, []damagedCase{
		{"prev-loop", prevLoop, 0, "/Prev loop", ""},
		{"self-length", selfLength, 0, "depends on itself", ""},
		{"nested-at-limit", nested(maxDepth), 3, "", ""},
		{"nested-past-limit", nested(maxDepth + 1), 0, fmt.Sprintf("nested deeper than %d", maxDepth), ""},
	})
}
