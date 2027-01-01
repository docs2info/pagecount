// Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

package pdf

// parse_test.go covers parsing behaviour where a mutation check found code changes that alter
// counts on real corpus files but fail no other test: keywords and "<<" in direct objects, the
// end of line after "stream", decoding each object stream once, damaged xref refusal on object
// streams, missing indirect object headers, and /W field widths of 0 and 8 in xref streams.

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseObjectForms(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<</A 1/B[true false null 2]>>", fmt.Sprint(Dict{"A": Number(1),
			"B": Array{true, false, nil, Number(2)}})},
		{"<</A<</B 1>>>>", fmt.Sprint(Dict{"A": Dict{"B": Number(1)}})},
		{"true", "true"},
		{"false", "false"},
	} {
		o, err := parseObject(&lexer{b: []byte(c.in)})
		if got := fmt.Sprint(o); err != nil || got != c.want {
			t.Errorf("%q: got %s, %v; want %s", c.in, got, err, c.want)
		}
	}
	if o, err := parseObject(&lexer{b: []byte("<<1 2>>")}); err == nil {
		t.Errorf("<<1 2>>: got %v, want error (dictionary key is not a name)", o)
	}
}

func TestStreamEOL(t *testing.T) {
	length := func(o any) (int, error) {
		n, _ := asInt(o)
		return n, nil
	}
	for _, c := range []struct{ name, eol string }{
		{"crlf", "\r\n"}, {"lf", "\n"}, {"cr", "\r"},
	} {
		b := []byte("1 0 obj\n<< /Length 2 >>\nstream" + c.eol + "ab\nendstream\nendobj\n")
		o, err := parseIndirect(b, 0, Ref{1, 0}, length)
		s, ok := o.(Stream)
		if err != nil || !ok || string(s.Raw) != "ab" {
			t.Errorf("%s: got %v, %v; want stream data \"ab\"", c.name, o, err)
		}
	}
}

// TestObjStmDecodedOnce checks each object stream is decoded once however many objects are read
// from it: the decoded bytes after a count are the xref stream's and the object stream's, once.
func TestObjStmDecodedOnce(t *testing.T) {
	d, err := openDocument(objstmPDF())
	if err != nil {
		t.Fatal(err)
	}
	if n, err := d.count(); err != nil || n != 3 {
		t.Fatalf("got %d, %v; want 3", n, err)
	}
	data, _ := objStm([]int{1, 2, 3, 4, 5}, []string{catalog, pagesNode("3 0 R 4 0 R 5 0 R", 3),
		page, page, page})
	const xrefBytes = 8 * 5 // 8 rows of /W [1 2 2]
	if want := xrefBytes + len(data); d.decoded != want {
		t.Errorf("decoded %d bytes, want %d (each stream once)", d.decoded, want)
	}
}

// xrefStreamPDF writes the 3-page base as plain objects indexed by an xref stream with field
// widths w. A zero first width means every row is type 1 (§7.5.8.2, Table 17).
func xrefStreamPDF(w [3]int) []byte {
	p := newPDF("1.5")
	o := baseObjs()
	for n := 1; n <= 5; n++ {
		p.obj(n, o[n])
	}
	xs := p.Len()
	rows := [][3]int{{0, 0, 65535}}
	if w[0] == 0 {
		rows[0] = [3]int{1, 0, 0}
	}
	for n := 1; n <= 5; n++ {
		rows = append(rows, [3]int{1, p.off[n], 0})
	}
	rows = append(rows, [3]int{1, xs, 0})
	p.stream(6, fmt.Sprintf("/Type /XRef /Size 7 /W [%d %d %d] /Root 1 0 R", w[0], w[1], w[2]),
		xrefRows(w, rows))
	fmt.Fprintf(p, "startxref\n%d\n%%%%EOF\n", xs)
	return p.Bytes()
}

func TestXRefStreamWidths(t *testing.T) {
	objstmDamaged := setStartxref(objstmPDF(), 3)
	runDamaged(t, []damagedCase{
		{"w-0-4-0", xrefStreamPDF([3]int{0, 4, 0}), 3, "", ""},
		{"w-1-8-1", xrefStreamPDF([3]int{1, 8, 1}), 3, "", ""},
		{"w-1-9-1", xrefStreamPDF([3]int{1, 9, 1}), 0, "/W field width not in 0..8", ""},
		{"objstm-bad-startxref", objstmDamaged, 0, "xref at offset", ""},
	})
	if !strings.Contains(string(objstmDamaged), "/Type /ObjStm") {
		t.Fatal("objstmPDF has no object stream")
	}
}

func TestParseIndirectNoHeader(t *testing.T) {
	for _, in := range []string{"not a header", "1 0 foo", "1 x obj"} {
		o, err := parseIndirect([]byte(in), 0, Ref{1, 0}, nil)
		if err == nil || !strings.Contains(err.Error(), "no object header") {
			t.Errorf("parseIndirect(%q): got %v, %v; want error containing %q",
				in, o, err, "no object header")
		}
	}
	w := newPDF("1.4")
	o := baseObjs()
	for n := 1; n <= 5; n++ {
		w.obj(n, o[n])
	}
	w.off[1] += 2 // points past "1 ", not at an "N G obj" header
	w.table(w.rowsFor(1, 2, 3, 4, 5), "<< /Size 6 /Root 1 0 R >>")
	runDamaged(t, []damagedCase{
		{"root-offset-not-header", w.Bytes(), 0, "no object header", ""},
	})
}
