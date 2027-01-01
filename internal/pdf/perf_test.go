// Copyright © 2026 Peter Williams. All rights reserved.

package pdf

// perf_test.go fails if CountPages gets slower or allocates more per page than the ceilings
// below allow, so a regression in speed or memory fails `go test ./...` like a wrong count does.

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// Ceilings per page, about 3× the values TestPerformanceCeiling measured on an Intel Core
// i7-9750H (2.60GHz, macOS 15.7, go1.26.4), so noise and slower CI runners pass but a regression
// fails. Wall time is the fastest of repeated calls; bytes are bytes allocated per call. A file
// CountPages refuses counts as one page. 05-deep-tree (10,000 nested /Pages nodes above one leaf)
// has its own row: its cost scales with its nodes, not its one page. Rows match by name prefix,
// first match wins.
var ceilings = []struct {
	input           string
	maxWallPerPage  time.Duration
	maxBytesPerPage int64
}{
	{"three", 16 * time.Microsecond, 4800},                 // measured 5.3µs, 1594 B
	{"damaged/05-deep-tree", 120 * time.Millisecond, 39e6}, // measured 29–45ms, 12.9 MB
	{"damaged/", 60 * time.Microsecond, 260e3},             // worst measured 20.6µs, 86.8 KB
	{"pages-", 14 * time.Microsecond, 3300},                // measured 4.2–4.5µs, 1105 B
}

// measure returns the fastest wall time and the mean allocated bytes of CountPages on b, over at
// least 5 calls and about 20ms.
func measure(b []byte) (time.Duration, int64) {
	var before, after runtime.MemStats
	fastest := time.Duration(1<<63 - 1)
	runs := 0
	runtime.ReadMemStats(&before)
	for start := time.Now(); runs < 5 || time.Since(start) < 20*time.Millisecond; runs++ {
		t := time.Now()
		_, _, _ = CountPages(b)
		fastest = min(fastest, time.Since(t))
	}
	runtime.ReadMemStats(&after)
	return fastest, int64(after.TotalAlloc-before.TotalAlloc) / int64(runs)
}

func TestPerformanceCeiling(t *testing.T) {
	for _, in := range benchInputs(t) {
		i := 0
		for i < len(ceilings) && !strings.HasPrefix(in.name, ceilings[i].input) {
			i++
		}
		if i == len(ceilings) {
			t.Fatalf("%s: no ceiling", in.name)
		}
		c := ceilings[i]
		wall, bytes := measure(in.b)
		pages := int64(max(in.pages, 1))
		wallPP, bytesPP := wall/time.Duration(pages), bytes/pages
		t.Logf("%s: %v/page, %d B/page", in.name, wallPP, bytesPP)
		if wallPP > c.maxWallPerPage {
			t.Errorf("%s: %v per page, ceiling %v", in.name, wallPP, c.maxWallPerPage)
		}
		if bytesPP > c.maxBytesPerPage {
			t.Errorf("%s: %d bytes per page, ceiling %d", in.name, bytesPP, c.maxBytesPerPage)
		}
	}
}
