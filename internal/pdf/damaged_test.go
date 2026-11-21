// damaged_test.go tests each rule of the README's "Damaged files: a choice" on its own: xref
// rebuild by scan, the root /Count, page tree damage and object stream headers.
// damaged_cases_test.go covers the replication files; these cases pin each rule's edges.

package pdf

import (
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

// TestRebuildXref: rule 1, the xref is rebuilt by scanning for "N G obj" when an offset doesn't
// hold the object it names or startxref or /Prev doesn't land on an xref section.
func TestRebuildXref(t *testing.T) {
	good := classicPDF(baseObjs(), "")
	update := func() *pdfWriter { // the base, then an update that drops page 5 from /Pages
		w := classicW(baseObjs(), "")
		prev := w.lastXref
		w.obj(2, pagesNode("3 0 R 4 0 R", 2))
		w.table([]xrow{{2, w.off[2], 0}}, fmt.Sprintf("<< /Size 6 /Root 1 0 R /Prev %d >>", prev))
		return w
	}
	prevW := classicW(baseObjs(), "")
	prevW.obj(2, pagesNode("3 0 R 4 0 R", 2))
	prevW.table([]xrow{{2, prevW.off[2], 0}}, "<< /Size 6 /Root 1 0 R /Prev 5 >>")

	inStream := variant(func(o map[int]string) {
		o[6] = "<< /Length 32 >>\nstream\n3 0 obj << /Type /Catalog >> endobj\nendstream"
	})()
	inStreamBroken := setStartxref(inStream, 1)

	noRoot := setStartxref([]byte(strings.Replace(string(good), "/Root 1 0 R", "", 1)), 1)

	objstm := func() []byte { // pages in an object stream, indexed by an xref stream only
		w := newPDF("1.5")
		o := baseObjs()
		w.obj(1, o[1])
		w.obj(2, o[2])
		data, first := objStm([]int{3, 4, 5}, []string{page, page, page})
		w.stream(6, fmt.Sprintf("/Type /ObjStm /N 3 /First %d /Filter /FlateDecode", first),
			deflate(data))
		xs := w.Len()
		rows := [][3]int{{0, 0, 65535}, {1, w.off[1], 0}, {1, w.off[2], 0}, {2, 6, 0}, {2, 6, 1},
			{2, 6, 2}, {1, w.off[6], 0}, {1, xs, 0}}
		w.xrefStream(7, "/Size 8 /Root 1 0 R", rows)
		return w.Bytes()
	}()

	runDamaged(t, []damagedCase{
		{"intact", good, 3, "", ""},
		{"startxref past end", setStartxref(good, len(good)+100), 3, "", "xref rebuilt by scan"},
		{"bad /Prev", prevW.Bytes(), 2, "", "xref rebuilt by scan"},
		{"last header wins", setStartxref(update().Bytes(), 1), 2, "", "xref rebuilt by scan"},
		{"header in stream ignored", inStreamBroken, 3, "", "xref rebuilt by scan"},
		{"catalog found without /Root", noRoot, 3, "", "xref rebuilt by scan"},
		{"object stream contents", setStartxref(objstm, 1), 3, "", "xref rebuilt by scan"},
		{"encrypted after rebuild", setStartxref(classicPDF(baseObjs(), " /Encrypt << >>"), 1), 0,
			"encrypted", ""},
		{"nothing to rebuild from", []byte("%PDF-1.4\nstartxref\n1\n%%EOF\n"), 0, "no /Root", ""},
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
