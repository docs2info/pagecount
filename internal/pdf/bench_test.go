// Copyright © 2026 Peter Williams. All rights reserved.

package pdf

// bench_test.go times CountPages on three.pdf, every damaged-case generator's output, and a
// generated 10,000-page file. Run with `go test -bench . -benchmem ./internal/pdf`.
// TestPerformanceCeiling (perf_test.go) holds the same inputs to fixed ceilings.

import (
	"fmt"
	"os"
	"sync"
	"testing"
)

// benchInput is one PDF to time; pages is the count CountPages returns for it.
type benchInput struct {
	name  string
	b     []byte
	pages int
}

// bigPages is the page count of the generated large file.
const bigPages = 10000

var bigOnce = sync.OnceValue(func() []byte { return bigPDF(bigPages, 100) })

// bigPDF writes an n-page PDF with a classic xref: catalog 1, root /Pages 2, and per-fanout
// intermediate /Pages nodes each holding up to fanout leaves, as page-tree writers do.
func bigPDF(n, fanout int) []byte {
	w := newPDF("1.4")
	inner := (n + fanout - 1) / fanout
	firstInner, firstLeaf := 3, 3+inner
	w.obj(1, catalog)
	kids := make([]byte, 0, inner*10)
	for i := range inner {
		kids = fmt.Appendf(kids, "%d 0 R ", firstInner+i)
	}
	w.obj(2, pagesNode(string(kids), n))
	for i := range inner {
		lo, hi := i*fanout, min((i+1)*fanout, n)
		kids = kids[:0]
		for p := lo; p < hi; p++ {
			kids = fmt.Appendf(kids, "%d 0 R ", firstLeaf+p)
		}
		w.obj(firstInner+i, fmt.Sprintf("<< /Type /Pages /Parent 2 0 R /Kids [%s] /Count %d >>",
			kids, hi-lo))
	}
	for p := range n {
		w.obj(firstLeaf+p, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 595 842] >>",
			firstInner+p/fanout))
	}
	last := firstLeaf + n - 1
	rows := []xrow{{0, -1, 65535}}
	for num := 1; num <= last; num++ {
		rows = append(rows, xrow{num, w.off[num], 0})
	}
	w.table(rows, fmt.Sprintf("<< /Size %d /Root 1 0 R >>", last+1))
	return w.Bytes()
}

// benchInputs returns three.pdf, the damaged-case generators' output (the bytes -update writes to
// testdata/damaged/, which is gitignored and so absent in CI), and the 10,000-page file.
func benchInputs(tb testing.TB) []benchInput {
	three, err := os.ReadFile("testdata/three.pdf")
	if err != nil {
		tb.Fatal(err)
	}
	in := []benchInput{{"three", three, 3}}
	for _, c := range damagedCases {
		in = append(in, benchInput{"damaged/" + c.name, c.gen(), c.want})
	}
	return append(in, benchInput{fmt.Sprintf("pages-%d", bigPages), bigOnce(), bigPages})
}

func BenchmarkCountPages(b *testing.B) {
	for _, in := range benchInputs(b) {
		b.Run(in.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(in.b)))
			for b.Loop() {
				_, _, _ = CountPages(in.b)
			}
		})
	}
}

// TestBigPDF checks the generated file counts as built, so the benchmark times a real walk.
func TestBigPDF(t *testing.T) {
	if n, _, err := CountPages(bigOnce()); n != bigPages || err != nil {
		t.Fatalf("got %d, %v; want %d", n, err, bigPages)
	}
}
