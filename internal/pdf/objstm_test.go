// Copyright © 2026 Peter Williams. All rights reserved.

package pdf

// objstm_test.go tests object-stream header bounds (/First clamping against trailing integers,
// stopping at a corrupt header token, negative /N, non-/ObjStm streams, index/offset mismatches),
// unsupported stream filters, truncated PNG predictor rows, and Paeth upper-left selection.

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// buildXRefObjStmPDF wraps a single object stream (numbered len(objNums)+1) and an xref stream
// around the given stream dictionary, raw payload, and object-stream entry indices.
func buildXRefObjStmPDF(stmDict string, stmRaw []byte, objNums []int) []byte {
	stmNum := len(objNums) + 1
	xrefNum := stmNum + 1
	w := newPDF("1.5")
	w.stream(stmNum, stmDict, stmRaw)
	xs := w.Len()
	rows := [][3]int{{0, 0, 65535}}
	for i := range objNums {
		rows = append(rows, [3]int{2, stmNum, i})
	}
	rows = append(rows, [3]int{1, w.off[stmNum], 0}, [3]int{1, xs, 0})
	w.stream(xrefNum, fmt.Sprintf("/Type /XRef /Size %d /W [1 2 2] /Root 1 0 R /Filter /FlateDecode",
		len(rows)), deflate(xrefRows([3]int{1, 2, 2}, rows)))
	fmt.Fprintf(w, "startxref\n%d\n%%%%EOF\n", xs)
	return w.Bytes()
}

// TestObjStmBoundsAndErrors covers /First clamping when object bodies begin with bare integers,
// stopping header parsing at a non-integer token, and refusing malformed object-stream headers.
func TestObjStmBoundsAndErrors(t *testing.T) {
	// Object 1 (at offset 0 of the body) is a bare integer followed by another integer (object 2
	// is a catalog referencing /Pages 3 0 R whose /Count is indirect object 1). With /N 6 and only
	// 5 real pairs before /First, loadObjStm must stop at data[:first] and warn instead of reading
	// the trailing body integers as a 6th header pair.
	trailingInts := func() []byte {
		data, first := objStm([]int{1, 2, 3, 4, 5}, []string{
			"1",
			"2",
			"<< /Type /Catalog /Pages 4 0 R >>",
			"<< /Type /Pages /Kids [5 0 R] /Count 1 0 R >>",
			page,
		})
		w := newPDF("1.5")
		w.stream(6, fmt.Sprintf("/Type /ObjStm /N 6 /First %d /Filter /FlateDecode", first),
			deflate(data))
		xs := w.Len()
		rows := [][3]int{
			{0, 0, 65535},
			{2, 6, 0}, {2, 6, 1}, {2, 6, 2}, {2, 6, 3}, {2, 6, 4},
			{1, w.off[6], 0}, {1, xs, 0},
		}
		w.stream(7, "/Type /XRef /Size 8 /W [1 2 2] /Root 3 0 R /Filter /FlateDecode",
			deflate(xrefRows([3]int{1, 2, 2}, rows)))
		fmt.Fprintf(w, "startxref\n%d\n%%%%EOF\n", xs)
		return w.Bytes()
	}()

	// Corrupt non-integer token mid-header followed by valid integer pairs: loadObjStm must break
	// at the bad token (not continue), leaving later objects missing from the header.
	badMidHeader := func() []byte {
		hdr := "1 0 bad 2 35 3 80 "
		body := catalog + "\n" + pagesNode("3 0 R", 1) + "\n" + page + "\n"
		data := append([]byte(hdr), body...)
		return buildXRefObjStmPDF(
			fmt.Sprintf("/Type /ObjStm /N 3 /First %d /Filter /FlateDecode", len(hdr)),
			deflate(data), []int{1, 2, 3})
	}()

	// Negative /N must refuse.
	negN := func() []byte {
		data, first := objStm([]int{1, 2, 3}, []string{catalog, pagesNode("3 0 R", 1), page})
		return buildXRefObjStmPDF(
			fmt.Sprintf("/Type /ObjStm /N -1 /First %d /Filter /FlateDecode", first),
			deflate(data), []int{1, 2, 3})
	}()

	// Stream whose /Type is not /ObjStm must refuse.
	wrongType := func() []byte {
		data, first := objStm([]int{1, 2, 3}, []string{catalog, pagesNode("3 0 R", 1), page})
		return buildXRefObjStmPDF(
			fmt.Sprintf("/Type /NotObjStm /N 3 /First %d /Filter /FlateDecode", first),
			deflate(data), []int{1, 2, 3})
	}()

	// Header lists object 99 at index 0 while xref asks for object 1 at index 0: must refuse.
	numMismatch := func() []byte {
		data, first := objStm([]int{99, 2, 3}, []string{catalog, pagesNode("3 0 R", 1), page})
		return buildXRefObjStmPDF(
			fmt.Sprintf("/Type /ObjStm /N 3 /First %d /Filter /FlateDecode", first),
			deflate(data), []int{1, 2, 3})
	}()

	// Object offset past end of decoded stream data: must refuse.
	offsetPastEnd := func() []byte {
		hdr := "1 9999 "
		data := append([]byte(hdr), catalog+"\n"...)
		return buildXRefObjStmPDF(
			fmt.Sprintf("/Type /ObjStm /N 1 /First %d /Filter /FlateDecode", len(hdr)),
			deflate(data), []int{1})
	}()

	runDamaged(t, []damagedCase{
		{"trailing integers past /First clamped", trailingInts, 1, "",
			"header holds 5 of /N 6 pairs"},
		{"corrupt token stops header scan", badMidHeader, 0, "has no index 1", ""},
		{"negative /N refused", negN, 0, "bad /N", ""},
		{"wrong /Type refused", wrongType, 0, "not a /Type /ObjStm stream", ""},
		{"header object number mismatch refused", numMismatch, 0, "holds object 99, want 1", ""},
		{"offset outside stream refused", offsetPastEnd, 0, "offset outside stream", ""},
	})
}

// TestObjStmUnsupportedFilterAndTruncatedPNG covers unsupported stream filters end-to-end on
// object streams and xref streams, truncated PNG predictor rows, and Paeth upper-left tie wins.
func TestObjStmUnsupportedFilterAndTruncatedPNG(t *testing.T) {
	// Object stream with an unsupported filter (/ASCIIHexDecode).
	unsupportedObjStm := func() []byte {
		data, first := objStm([]int{1, 2, 3}, []string{catalog, pagesNode("3 0 R", 1), page})
		return buildXRefObjStmPDF(
			fmt.Sprintf("/Type /ObjStm /N 3 /First %d /Filter /ASCIIHexDecode", first),
			data, []int{1, 2, 3})
	}()

	// Object stream with a filter chain ending in an unsupported filter.
	unsupportedChain := func() []byte {
		data, first := objStm([]int{1, 2, 3}, []string{catalog, pagesNode("3 0 R", 1), page})
		return buildXRefObjStmPDF(
			fmt.Sprintf("/Type /ObjStm /N 3 /First %d /Filter [/FlateDecode /ASCII85Decode]", first),
			deflate(data), []int{1, 2, 3})
	}()

	// XRef stream using /Predictor 12 /Columns 5 whose inflated payload is truncated mid-row.
	truncatedPNGXRef := func() []byte {
		w := newPDF("1.5")
		w.obj(1, catalog)
		w.obj(2, pagesNode("3 0 R", 1))
		w.obj(3, page)
		xs := w.Len()
		// Columns=5 → each PNG row is 6 bytes; 5 bytes is not a whole number of rows.
		badPNG := deflate([]byte{0, 1, 2, 3, 4})
		w.stream(4, "/Type /XRef /Size 5 /W [1 2 2] /Root 1 0 R /Filter /FlateDecode "+
			"/DecodeParms << /Predictor 12 /Columns 5 >>", badPNG)
		fmt.Fprintf(w, "startxref\n%d\n%%%%EOF\n", xs)
		return w.Bytes()
	}()

	runDamaged(t, []damagedCase{
		{"unsupported /ObjStm filter refused", unsupportedObjStm, 0, "unsupported filter", ""},
		{"unsupported filter chain refused", unsupportedChain, 0, "unsupported filter", ""},
		{"truncated PNG predictor row in xref refused", truncatedPNGXRef, 0,
			"PNG predictor: data is not whole rows", ""},
	})

	// Direct decodeStream check for truncated PNG predictor row.
	s := Stream{
		Dict: Dict{
			"Filter":      Name("FlateDecode"),
			"DecodeParms": parms(12, 1, 8, 5),
		},
		Raw: deflate([]byte{0, 1, 2, 3, 4}),
	}
	if _, err := decodeStream(s, 1024); err == nil ||
		!strings.Contains(err.Error(), "PNG predictor: data is not whole rows") {
		t.Errorf("decodeStream truncated PNG: got %v; want not whole rows error", err)
	}

	// Paeth predictor where upper-left c=20 strictly wins:
	// row 0: [20, 30]; row 1 byte 0: up=20, residual=246 (-10 mod 256) → 10;
	// row 1 byte 1: left=10, up=30, upLeft=20 → p=20, pa=10, pb=10, pc=0 → predicts 20, +5 → 25.
	paethUpperLeft := []byte{0, 20, 30, 4, 246, 5}
	got, err := unpredict(append([]byte(nil), paethUpperLeft...), parms(12, 1, 8, 2))
	if err != nil {
		t.Fatalf("unpredict paeth upper-left: %v", err)
	}
	want := []byte{20, 30, 10, 25}
	if !bytes.Equal(got, want) {
		t.Errorf("unpredict paeth upper-left = %v, want %v", got, want)
	}
}
