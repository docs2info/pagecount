// Copyright © 2026 Peter Williams. All rights reserved.

package pdf

// damaged_test.go tests damaged-file handling on its own: damaged xref refusal, the root /Count,
// page tree damage and object stream headers.
// damaged_cases_test.go covers the replication files; these cases pin each rule's edges.

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type damagedCase struct {
	name string
	in   []byte
	want int
	err  string // substring of the error; "" for a count
	warn string // substring of one warning; "" for none
}

func runDamaged(t *testing.T, cases []damagedCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n, warns, err := CountPages(c.in)
			switch {
			case c.err != "":
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Errorf("got %d, %v; want error containing %q", n, err, c.err)
				}
			case err != nil || n != c.want:
				t.Errorf("got %d, %v; want %d", n, err, c.want)
			case c.warn == "" && len(warns) > 0:
				t.Errorf("got warnings %q; want none", warns)
			case c.warn != "" && !slices.ContainsFunc(warns, func(w string) bool {
				return strings.Contains(w, c.warn)
			}):
				t.Errorf("got warnings %q; want one containing %q", warns, c.warn)
			}
		})
	}
}

// TestDamagedXref: an unreadable startxref or /Prev is refused cleanly rather than rebuilt.
func TestDamagedXref(t *testing.T) {
	good := classicPDF(baseObjs(), "")
	prevW := classicW(baseObjs(), "")
	prevW.obj(2, pagesNode("3 0 R 4 0 R", 2))
	prevW.table([]xrow{{2, prevW.off[2], 0}}, "<< /Size 6 /Root 1 0 R /Prev 5 >>")

	runDamaged(t, []damagedCase{
		{"intact", good, 3, "", ""},
		{"startxref past end", setStartxref(good, len(good)+100), 0, "offset outside file", ""},
		{"bad /Prev", prevW.Bytes(), 0, "xref at offset", ""},
		{"bad startxref", []byte("%PDF-1.4\nstartxref\n1\n%%EOF\n"), 0, "xref at offset", ""},
		{"no startxref still refused", good[:strings.LastIndex(string(good), "startxref")], 0,
			"no startxref", ""},
	})
}

// TestRootCount: rule 2, the walked count is returned; a root /Count that is missing refuses, and
// one that is non-integer, out of range or different is a warning. Inner /Count is not checked.
func TestRootCount(t *testing.T) {
	withCount := func(c string) []byte {
		return variant(func(o map[int]string) {
			o[2] = "<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R]" + c + " >>"
		})()
	}
	indirect := variant(func(o map[int]string) {
		o[2] = "<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 6 0 R >>"
		o[6] = "3"
	})()
	inner := variant(func(o map[int]string) {
		o[2] = pagesNode("6 0 R", 3)
		o[6] = "<< /Type /Pages /Parent 2 0 R /Kids [3 0 R 4 0 R 5 0 R] /Count 99 >>"
	})()
	runDamaged(t, []damagedCase{
		{"agrees", withCount(" /Count 3"), 3, "", ""},
		{"indirect agrees", indirect, 3, "", ""},
		{"higher", withCount(" /Count 4"), 3, "", "/Count 4 disagrees with walked tree 3"},
		{"real", withCount(" /Count 2.5"), 3, "", "/Count 2.5 disagrees with walked tree 3"},
		{"name", withCount(" /Count /Three"), 3, "", "/Count /Three disagrees with walked tree 3"},
		{"beyond 2^53", withCount(" /Count 9007199254740993"), 3, "", "disagrees with walked tree 3"},
		{"missing", withCount(""), 0, "/Pages has no /Count", ""},
		{"null is missing", withCount(" /Count null"), 0, "/Pages has no /Count", ""},
		{"inner /Count ignored", inner, 3, "", ""},
	})
}

// TestTreeDamage: rule 3, a kid that isn't an inner node is a page; a /Page with /Kids refuses;
// cycles are skipped; non-array /Kids contribute their node's /Count.
func TestTreeDamage(t *testing.T) {
	v := func(edit func(map[int]string)) []byte { return variant(edit)() }
	runDamaged(t, []damagedCase{
		{"cycle counts distinct pages", v(func(o map[int]string) {
			o[2] = pagesNode("3 0 R 6 0 R", 3)
			o[6] = "<< /Type /Pages /Kids [4 0 R 5 0 R 6 0 R 3 0 R] /Count 2 >>"
		}), 3, "", "cycle in page tree"},
		{"untyped node with /Kids is inner", v(func(o map[int]string) {
			o[2] = pagesNode("6 0 R", 3)
			o[6] = "<< /Kids [3 0 R 4 0 R 5 0 R] >>"
		}), 3, "", "node with /Kids has no /Type; walked as /Pages"},
		{"other /Type is a page", v(func(o map[int]string) {
			o[5] = "<< /Type /Annot /Parent 2 0 R >>"
		}), 3, "", "node with /Type /Annot counted as a page"},
		{"null kid is a page", v(func(o map[int]string) { o[2] = pagesNode("3 0 R 4 0 R null", 3) }),
			3, "", "kid null is not a dictionary"},
		{"missing kid is a page", v(func(o map[int]string) { o[2] = pagesNode("3 0 R 4 0 R 9 0 R", 3) }),
			3, "", "kid 9 0 R (missing or free)"},
		{"repeated kid counts once", v(func(o map[int]string) { o[2] = pagesNode("3 0 R 3 0 R", 1) }),
			1, "", ""},
		{"shared inner node DAG not a cycle", v(func(o map[int]string) {
			// Inner /Pages node 8 is reached via branch 6 and then branch 7: after leaving 6→8,
			// delete(onPath, 8) must clear 8 from the ancestor stack so branch 7 skips it via
			// seen without emitting a false "cycle in page tree" warning.
			o[2] = pagesNode("6 0 R 7 0 R", 2)
			o[6] = pagesNode("8 0 R 3 0 R", 2)
			o[7] = pagesNode("8 0 R", 1)
			o[8] = pagesNode("4 0 R", 1)
		}), 2, "", ""},
		{"/Page with /Kids refuses", v(func(o map[int]string) {
			o[5] = "<< /Type /Page /Parent 2 0 R /Kids [] >>"
		}), 0, "/Page node has /Kids", ""},
		{"root /Page with /Kids refuses", v(func(o map[int]string) {
			o[1] = "<< /Type /Catalog /Pages 3 0 R >>"
			o[3] = "<< /Type /Page /Kids [4 0 R] >>"
		}), 0, "/Page node has /Kids", ""},
		{"root is a page", v(func(o map[int]string) { o[1] = "<< /Type /Catalog /Pages 4 0 R >>" }),
			1, "", "catalog /Pages is not a /Pages node"},
		{"root not a dictionary refuses", v(func(o map[int]string) {
			o[1] = "<< /Type /Catalog /Pages 9 0 R >>"
		}), 0, "unresolvable /Pages", ""},
		{"inner /Kids not array refuses", v(func(o map[int]string) {
			o[2] = pagesNode("3 0 R 6 0 R", 3)
			o[6] = "<< /Type /Pages /Kids 4 0 R /Count 2 >>"
		}), 0, "/Kids is not an array", ""},
		{"/Kids missing refuses", v(func(o map[int]string) {
			o[2] = "<< /Type /Pages /Count 3 >>"
		}), 0, "/Kids is not an array", ""},
		{"/Kids not array, /Count unusable refuses", v(func(o map[int]string) {
			o[2] = "<< /Type /Pages /Kids 7 /Count -3 >>"
		}), 0, "/Kids is not an array", ""},
	})
}

// TestObjStmHeader: rule 4, an object stream header is read up to /N pairs or the first token
// that isn't a pair of integers; a /First outside the data is taken to be where the pairs end.
func TestObjStmHeader(t *testing.T) {
	runDamaged(t, []damagedCase{
		{"intact", badObjStm(3, 0), 3, "", ""},
		{"/N too high", badObjStm(9, 0), 3, "", "header holds 3 of /N 9 pairs"},
		{"/First past end", badObjStm(3, 1), 3, "", "/First outside the data"},
		{"/First past end and /N too high", badObjStm(7, 50), 3, "", "/First outside the data"},
	})
	// /N 2 leaves object 5 out of the header: the xref's index 2 for it doesn't exist, which is
	// an error, not a page.
	if _, _, err := CountPages(badObjStm(2, 0)); err == nil || !strings.Contains(err.Error(),
		"has no index 2") {
		t.Errorf("/N too low: got %v; want error containing %q", err, "has no index 2")
	}
}

// TestXrefLocalRecovery covers bounded local xref search near startxref and indexed /Type /Catalog
// fallback on unusable classic trailers, verifying that neither scans the full file nor revives
// deleted objects.
func TestXrefLocalRecovery(t *testing.T) {
	// bug_664284: 4 extra bytes in the binary header shift startxref and every object offset by +4.
	onePage := func() *pdfWriter {
		w := newPDF("1.7")
		w.obj(1, catalog)
		w.obj(2, pagesNode("3 0 R", 1))
		w.obj(3, page)
		return w
	}
	shifted4 := func() []byte {
		w := onePage()
		// Omit endobj on an unreferenced trailing object, matching bug_664284.pdf.
		w.off[4] = w.Len()
		w.WriteString("4 0 obj\n<< /Type /Page >>\n")
		w.table(w.rowsFor(1, 2, 3, 4), "<< /Size 5 /Root 1 0 R >>")
		raw := w.Bytes()
		// Expand the 4-byte binary comment by 4 bytes without updating xref/startxref offsets.
		i := bytes.IndexByte(raw, '\n') + 1
		return slices.Concat(raw[:i], []byte("%%%%"), raw[i:])
	}()

	// Shifted xref stream (+4 bytes in header shift both startxref and every entry offset).
	shiftedXRefStm := func() []byte {
		raw := xrefStreamPDF([3]int{1, 4, 0})
		i := bytes.IndexByte(raw, '\n') + 1
		return slices.Concat(raw[:i], []byte("%%%%"), raw[i:])
	}()

	// Classic 3-page file with startxref shifted backward inside the xref table (+5 past "xref").
	baseW := classicW(baseObjs(), "")
	baseBytes := baseW.Bytes()
	startxrefAfter5 := setStartxref(baseBytes, baseW.lastXref+5)
	startxrefBeyondFwd := setStartxref(baseBytes, baseW.lastXref-xrefSearchFwd-1)
	startxrefBeyondBack := setStartxref(baseBytes, baseW.lastXref+xrefSearchBack+1)

	// Incremental update with startxref off by 3 that drops page 3 and marks object 3 free.
	shiftedDelW := classicW(baseObjs(), "")
	prevDel := shiftedDelW.lastXref
	shiftedDelW.obj(2, pagesNode("4 0 R 5 0 R", 2))
	shiftedDelW.table([]xrow{{2, shiftedDelW.off[2], 0}, {3, -1, 1}},
		fmt.Sprintf("<< /Size 6 /Root 1 0 R /Prev %d >>", prevDel))
	shiftedDel := setStartxref(shiftedDelW.Bytes(), shiftedDelW.lastXref-3)

	// Valid classic xref table followed by a hex string, an unterminated dict, or no trailer.
	withTrailer := func(tr string) []byte {
		w := onePage()
		w.table(w.rowsFor(1, 2, 3), tr)
		return w.Bytes()
	}
	trailerHex := withTrailer("<0000deadbabe0000>")
	trailerUnterminated := withTrailer("<<\n  /Size 4\n  /Root 1 0 R")
	trailerMissing := bytes.Replace(withTrailer("<< /Size 4 /Root 1 0 R >>"),
		[]byte("trailer\n<< /Size 4 /Root 1 0 R >>\n"), nil, 1)

	// Shifted startxref (+4) combined with a hex-string trailer.
	shiftedAndHex := func() []byte {
		i := bytes.IndexByte(trailerHex, '\n') + 1
		return slices.Concat(trailerHex[:i], []byte("%%%%"), trailerHex[i:])
	}()

	// Bad trailer where the only /Type /Catalog object is marked free in xref: must refuse.
	freedOnlyCatalog := func() []byte {
		w := onePage()
		rows := []xrow{{0, -1, 65535}, {1, -1, 1}, {2, w.off[2], 0}, {3, w.off[3], 0}}
		w.table(rows, "<0000deadbabe0000>")
		return w.Bytes()
	}()

	// Bad trailer where a newer catalog 4 is freed in an update and catalog 1 stays active:
	// must pick 1 0 R, never reviving 4 0 R.
	freedNewerCatalog := func() []byte {
		w := onePage()
		w.obj(4, "<< /Type /Catalog /Pages 5 0 R >>")
		w.obj(5, pagesNode("3 0 R 3 0 R", 2))
		rows := []xrow{{0, -1, 65535}, {1, w.off[1], 0}, {2, w.off[2], 0}, {3, w.off[3], 0},
			{4, -1, 1}, {5, w.off[5], 0}}
		w.table(rows, "<0000deadbabe0000>")
		return w.Bytes()
	}()

	// Bad trailer where catalog exists only in raw bytes (not indexed in xref): must refuse.
	unindexedCatalog := func() []byte {
		w := newPDF("1.7")
		w.obj(1, catalog) // written to bytes, omitted from xref
		w.obj(2, pagesNode("3 0 R", 1))
		w.obj(3, page)
		w.table([]xrow{{0, -1, 65535}, {2, w.off[2], 0}, {3, w.off[3], 0}}, "<0000deadbabe0000>")
		return w.Bytes()
	}()

	runDamaged(t, []damagedCase{
		{"bug_664284 shifted +4", shifted4, 1, "", "startxref"},
		{"shifted xref stream +4", shiftedXRefStm, 3, "", "startxref"},
		{"startxref +5 past xref", startxrefAfter5, 3, "", "startxref"},
		{"startxref beyond forward window", startxrefBeyondFwd, 0, "xref at offset", ""},
		{"startxref beyond backward window", startxrefBeyondBack, 0, "xref at offset", ""},
		{"shifted update preserves free entry", shiftedDel, 2, "", "startxref"},
		{"trailer_as_hexstring", trailerHex, 1, "", "using catalog 1 0 R from xref"},
		{"trailer_unterminated", trailerUnterminated, 1, "", "using catalog 1 0 R from xref"},
		{"trailer missing", trailerMissing, 1, "", "using catalog 1 0 R from xref"},
		{"shifted + hex trailer", shiftedAndHex, 1, "", "using catalog 1 0 R from xref"},
		{"freed only catalog refused", freedOnlyCatalog, 0, "trailer is not a dictionary", ""},
		{"freed newer catalog not revived", freedNewerCatalog, 1, "",
			"using catalog 1 0 R from xref"},
		{"unindexed catalog not scanned", unindexedCatalog, 0, "trailer is not a dictionary", ""},
	})

	// Directly verify free entry 3 in shiftedDel resolves to nil (not revived).
	d, err := openDocument(shiftedDel)
	if err != nil {
		t.Fatalf("openDocument(shiftedDel): %v", err)
	}
	if e := d.xref[3]; e.typ != 0 {
		t.Errorf("shiftedDel xref[3].typ = %d, want 0 (free)", e.typ)
	}
	if o, err := d.object(Ref{3, 0}); err != nil || o != nil {
		t.Errorf("shiftedDel object(3 0 R) = %v, %v; want nil, nil", o, err)
	}
}

// TestXrefLocalRecoveryEdges pins findNearbyXref search bounds (-16/-17, +64/+65), mid-token
// rejection, forward-before-backward tie-breaking, shifted /Prev reuse of xrefShift, decode-budget
// rollback on failed xref-stream probes, findCatalog object-number/generation tie-breaking, and
// compressed xref-stream type-0 free entries.
func TestXrefLocalRecoveryEdges(t *testing.T) {
	// Pad before "xref" with non-whitespace tokens ("x ") so readSection at off fails immediately
	// instead of skipping whitespace into "xref", forcing findNearbyXref to run on exact shifts
	// (+64/+65 forward and -16/-17 backward).
	paddedW := newPDF("1.7")
	paddedW.obj(1, catalog)
	paddedW.obj(2, pagesNode("3 0 R", 1))
	paddedW.obj(3, page)
	paddedW.WriteString(strings.Repeat("x ", 40))
	paddedW.table(paddedW.rowsFor(1, 2, 3), "<< /Size 4 /Root 1 0 R >>")
	padded := paddedW.Bytes()
	// Use literal 64/65 and 16/17 rather than xrefSearchFwd/xrefSearchBack so tests pin the
	// numeric window instead of moving with a mutated constant.
	exactFwd64 := setStartxref(padded, paddedW.lastXref-64)
	pastFwd65 := setStartxref(padded, paddedW.lastXref-65)
	exactBack16 := setStartxref(padded, paddedW.lastXref+16)
	pastBack17 := setStartxref(padded, paddedW.lastXref+17)

	// Mid-token "axref" must not match as a classic xref section because 'a' is a regular byte.
	midToken := func() []byte {
		w := newPDF("1.7")
		w.obj(1, catalog)
		w.obj(2, pagesNode("3 0 R", 1))
		w.obj(3, page)
		w.WriteString("   a")
		w.table(w.rowsFor(1, 2, 3), "<< /Size 4 /Root 1 0 R >>")
		return setStartxref(w.Bytes(), w.lastXref-3)
	}()

	// Deterministic tie-break: place a readable-entries-only section at off-15 and a complete
	// 2-page xref section at off+15. Forward (+delta) must win over backward (-delta).
	tieBreak := func() []byte {
		w := newPDF("1.7")
		w.obj(1, catalog)
		w.obj(2, pagesNode("3 0 R 4 0 R", 2))
		w.obj(3, page)
		w.obj(4, page)
		p1 := w.Len()
		// 24 bytes: "xref\n1 1\n15 0 n\ntrailer\n" followed by 6 spaces → p2 = p1 + 30 (delta = 15).
		fmt.Fprintf(w, "xref\n1 1\n%d 0 n\ntrailer\n", w.off[1])
		for w.Len() < p1+30 {
			w.WriteByte(' ')
		}
		if w.Len() != p1+30 {
			t.Fatalf("tieBreak layout: got gap %d, want 30", w.Len()-p1)
		}
		w.table(w.rowsFor(1, 2, 3, 4), "<< /Size 5 /Root 1 0 R >>")
		return setStartxref(w.Bytes(), p1+15)
	}()

	// Shifted /Prev chain: incremental update (2 pages) with 4 extra header bytes shifting
	// startxref, /Prev, and every object offset by +4.
	shiftedPrev := func() []byte {
		raw := incrementalPDF()
		i := bytes.IndexByte(raw, '\n') + 1
		return slices.Concat(raw[:i], []byte("%%%%"), raw[i:])
	}()

	// Bad /Prev trailer when the newer section already supplied /Root: must refuse instead of
	// falling back to findCatalog.
	prevBadTrailer := func() []byte {
		w := newPDF("1.7")
		w.obj(1, catalog)
		w.obj(2, pagesNode("3 0 R", 1))
		w.obj(3, page)
		prev := w.Len()
		w.WriteString("xref\n0 4\n")
		fmt.Fprintf(w, "%010d %05d f \n", 0, 65535)
		fmt.Fprintf(w, "%010d %05d n \n", w.off[1], 0)
		fmt.Fprintf(w, "%010d %05d n \n", w.off[2], 0)
		fmt.Fprintf(w, "%010d %05d n \n", w.off[3], 0)
		w.WriteString("trailer\n<0000deadbabe0000>\n")
		w.table([]xrow{{3, w.off[3], 0}}, fmt.Sprintf("<< /Size 4 /Root 1 0 R /Prev %d >>", prev))
		return w.Bytes()
	}()

	// findCatalog descending object-number tie-break: both 1 0 R (1 page) and 6 0 R (2 pages) are
	// live /Type /Catalog objects; 6 0 R must win.
	highestCatalog := func() []byte {
		w := newPDF("1.7")
		w.obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
		w.obj(2, pagesNode("3 0 R", 1))
		w.obj(3, page)
		w.obj(4, page)
		w.obj(6, "<< /Type /Catalog /Pages 7 0 R >>")
		w.obj(7, pagesNode("3 0 R 4 0 R", 2))
		w.table(w.rowsFor(1, 2, 3, 4, 6, 7), "<0000deadbabe0000>")
		return w.Bytes()
	}()

	// findCatalog non-zero generation: live catalog is 1 2 obj with xref gen 2.
	nonzeroGenCatalog := func() []byte {
		w := newPDF("1.7")
		w.off[1] = w.Len()
		w.WriteString("1 2 obj\n" + catalog + "\nendobj\n")
		w.obj(2, pagesNode("3 0 R", 1))
		w.obj(3, page)
		rows := []xrow{{0, -1, 65535}, {1, w.off[1], 2}, {2, w.off[2], 0}, {3, w.off[3], 0}}
		w.table(rows, "<0000deadbabe0000>")
		return w.Bytes()
	}()

	// Compressed xref-stream incremental update marking object 5 free (type 0).
	xrefStmFree := func() []byte {
		w := newPDF("1.5")
		w.obj(1, catalog)
		w.obj(2, pagesNode("3 0 R 4 0 R 5 0 R", 3))
		w.obj(3, page)
		w.obj(4, page)
		w.obj(5, page)
		xs1 := w.Len()
		rows1 := [][3]int{
			{0, 0, 65535},
			{1, w.off[1], 0}, {1, w.off[2], 0}, {1, w.off[3], 0}, {1, w.off[4], 0}, {1, w.off[5], 0},
			{1, xs1, 0},
		}
		w.stream(6, "/Type /XRef /Size 7 /W [1 2 2] /Root 1 0 R /Filter /FlateDecode",
			deflate(xrefRows([3]int{1, 2, 2}, rows1)))

		w.obj(2, pagesNode("3 0 R 4 0 R", 2))
		xs2 := w.Len()
		// Update object 2 and mark object 5 free (type 0) via /Index [2 1 5 1 7 1].
		rows2 := [][3]int{
			{1, w.off[2], 0},
			{0, 0, 1},
			{1, xs2, 0},
		}
		w.stream(7, fmt.Sprintf("/Type /XRef /Size 8 /Index [2 1 5 1 7 1] /W [1 2 2] "+
			"/Root 1 0 R /Prev %d /Filter /FlateDecode", xs1),
			deflate(xrefRows([3]int{1, 2, 2}, rows2)))
		fmt.Fprintf(w, "startxref\n%d\n%%%%EOF\n", xs2)
		return w.Bytes()
	}()

	runDamaged(t, []damagedCase{
		{"exact forward bound +64", exactFwd64, 1, "", "startxref"},
		{"past forward bound +65 refused", pastFwd65, 0, "xref at offset", ""},
		{"exact backward bound -16", exactBack16, 1, "", "startxref"},
		{"past backward bound -17 refused", pastBack17, 0, "xref at offset", ""},
		{"mid-token axref rejected", midToken, 0, "xref at offset", ""},
		{"tie-break forward beats backward", tieBreak, 2, "", "startxref"},
		{"shifted /Prev reuses xrefShift", shiftedPrev, 2, "", "startxref"},
		{"bad /Prev trailer with Root refused", prevBadTrailer, 0, "trailer is not a dictionary", ""},
		{"findCatalog picks highest obj num", highestCatalog, 2, "",
			"using catalog 6 0 R from xref"},
		{"findCatalog preserves non-zero gen", nonzeroGenCatalog, 1, "",
			"using catalog 1 2 R from xref"},
		{"xref stream type-0 free entry", xrefStmFree, 2, "", ""},
	})

	// Directly verify compressed xref-stream type-0 entry hides older object 5.
	dFree, err := openDocument(xrefStmFree)
	if err != nil {
		t.Fatalf("openDocument(xrefStmFree): %v", err)
	}
	if e := dFree.xref[5]; e.typ != 0 {
		t.Errorf("xrefStmFree xref[5].typ = %d, want 0 (free)", e.typ)
	}
	if o, err := dFree.object(Ref{5, 0}); err != nil || o != nil {
		t.Errorf("xrefStmFree object(5 0 R) = %v, %v; want nil, nil", o, err)
	}

	// Verify findNearbyXref bounds check on out-of-range offsets and d.decoded rollback when a
	// probed /Type /XRef stream decodes bytes before failing /W validation.
	w := newPDF("1.5")
	probeOff := w.Len()
	// Bad /W [1 2] (only 2 elements): readXRefStream decodes the 64-byte payload before failing.
	w.stream(9, "/Type /XRef /Size 2 /W [1 2] /Filter /FlateDecode",
		deflate(bytes.Repeat([]byte{0x41}, 64)))
	dProbe := &document{b: w.Bytes(), xref: map[int]xrefEntry{}, trailer: Dict{},
		cache: map[Ref]any{}, objstm: map[int]*objStream{}, loading: map[int]bool{}}
	if _, _, _, _, ok := dProbe.findNearbyXref(-1); ok {
		t.Error("findNearbyXref(-1) returned ok, want false")
	}
	if _, _, _, _, ok := dProbe.findNearbyXref(len(dProbe.b)); ok {
		t.Error("findNearbyXref(len(b)) returned ok, want false")
	}
	if _, _, _, _, ok := dProbe.findNearbyXref(probeOff - 1); ok {
		t.Error("findNearbyXref on invalid /W xref stream returned ok, want false")
	}
	if dProbe.decoded != 0 {
		t.Errorf("d.decoded after failed xref probe = %d, want 0", dProbe.decoded)
	}
}
