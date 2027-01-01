// Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

package pdf

// decode_test.go pins decodeStream and unpredict to outputs worked out by hand: each PNG filter
// type, Paeth ties, pixels wider than a byte, the bounds on /Colors, /Columns and
// /BitsPerComponent, filter chains, truncated zlib data, and the decoded-size limit. A mutation
// check found these untested.

import (
	"bytes"
	"fmt"
	"testing"
)

// parms returns a /DecodeParms dictionary with /Predictor pred, /Colors colors,
// /BitsPerComponent bpc and /Columns cols.
func parms(pred, colors, bpc, cols int) Dict {
	return Dict{"Predictor": Number(pred), "Colors": Number(colors),
		"BitsPerComponent": Number(bpc), "Columns": Number(cols)}
}

func TestUnpredict(t *testing.T) {
	ones := func(n int) []byte { return bytes.Repeat([]byte{1}, n) }
	for _, c := range []struct {
		name string
		in   []byte
		p    Dict
		want string // fmt of the output bytes, or "error"
	}{
		{"none", []byte{1, 2}, nil, "[1 2]"},
		// Rows of 2: None, Sub, Up, Average, Paeth (§7.4.4.4).
		{"png-each-type", []byte{0, 10, 20, 1, 5, 3, 2, 1, 1, 3, 4, 4, 4, 1, 1}, parms(12, 1, 8, 2),
			"[10 20 5 8 6 9 7 12 8 13]"},
		// Paeth at (left 3, up 6, upper-left 5): pa = pc = 1 < pb, so left wins.
		{"paeth-tie-left", []byte{0, 5, 6, 4, 254, 0}, parms(12, 1, 8, 2), "[5 6 3 3]"},
		// Paeth at (left 6, up 3, upper-left 5): pb = pc = 1 < pa, so up wins.
		{"paeth-tie-up", []byte{0, 5, 3, 4, 1, 0}, parms(12, 1, 8, 2), "[5 3 6 3]"},
		// Two bytes per pixel: Sub adds the byte two back.
		{"sub-2-bytes", []byte{1, 1, 2, 3, 4}, parms(11, 2, 8, 2), "[1 2 4 6]"},
		// Eight bytes per pixel, two pixels: the second pixel adds the first.
		{"sub-8-bytes", append([]byte{1}, ones(16)...), parms(11, 8, 8, 2),
			"[1 1 1 1 1 1 1 1 2 2 2 2 2 2 2 2]"},
		{"png-10", []byte{0, 7}, parms(10, 1, 8, 1), "[7]"},
		{"png-15", []byte{0, 7}, parms(15, 1, 8, 1), "[7]"},
		{"pred-9", []byte{0, 7}, parms(9, 1, 8, 1), "error"},
		{"pred-16", []byte{0, 7}, parms(16, 1, 8, 1), "error"},
		{"bad-type", []byte{5, 7}, parms(12, 1, 8, 1), "error"},
		{"part-row", []byte{0, 7, 8}, parms(12, 1, 8, 1), "error"},
		{"colors-0", nil, parms(12, 0, 8, 1), "error"},
		{"colors-32", nil, parms(12, 32, 8, 1), "[]"},
		{"colors-33", nil, parms(12, 33, 8, 1), "error"},
		{"cols-0", nil, parms(12, 1, 8, 0), "error"},
		{"cols-2^24", nil, parms(12, 1, 8, 1<<24), "[]"},
		{"cols-2^24+1", nil, parms(12, 1, 8, 1<<24+1), "error"},
		{"bpc-1", []byte{0, 0xa5}, parms(12, 1, 1, 8), "[165]"},
		{"bpc-16", []byte{1, 1, 2, 3, 4}, parms(11, 1, 16, 2), "[1 2 4 6]"},
		{"bpc-3", nil, parms(12, 1, 3, 1), "error"},
		{"bpc-32", nil, parms(12, 1, 32, 1), "error"},
		{"tiff-bpc-16", []byte{1, 2}, parms(2, 1, 16, 1), "error"},
		{"tiff-rows", []byte{1, 2, 3, 4}, parms(2, 1, 8, 2), "[1 3 3 7]"},
	} {
		out, err := unpredict(append([]byte{}, c.in...), c.p)
		got := fmt.Sprint(out)
		if err != nil {
			got = "error"
		}
		if got != c.want {
			t.Errorf("%s: got %s (%v), want %s", c.name, got, err, c.want)
		}
	}
}

func TestDecodeStream(t *testing.T) {
	plain := []byte("hello, page tree")
	z := deflate(plain)
	png := deflate([]byte{2, 1, 2})
	for _, c := range []struct {
		name  string
		s     Stream
		limit int
		want  string // the decoded text, or "error"
	}{
		{"no-filter", Stream{Dict{}, plain}, 100, string(plain)},
		{"flate", Stream{Dict{"Filter": Name("FlateDecode")}, z}, 100, string(plain)},
		{"flate-twice", Stream{Dict{"Filter": Array{Name("FlateDecode"), Name("FlateDecode")}},
			deflate(z)}, 100, string(plain)},
		{"filter-number", Stream{Dict{"Filter": Number(1)}, z}, 100, "error"},
		{"filter-unsupported", Stream{Dict{"Filter": Name("ASCIIHexDecode")}, plain}, 100, "error"},
		{"not-zlib", Stream{Dict{"Filter": Name("FlateDecode")}, plain}, 100, "error"},
		{"no-trailer", Stream{Dict{"Filter": Name("FlateDecode")}, z[:len(z)-4]}, 100,
			string(plain)},
		{"corrupt", Stream{Dict{"Filter": Name("FlateDecode")},
			append(append([]byte{}, z[:2]...), 0xff, 0xff, 0xff, 0xff)}, 100, "error"},
		{"at-limit", Stream{Dict{"Filter": Name("FlateDecode")}, z}, len(plain), string(plain)},
		{"over-limit", Stream{Dict{"Filter": Name("FlateDecode")}, z}, len(plain) - 1, "error"},
		{"parms-dict", Stream{Dict{"Filter": Name("FlateDecode"),
			"DecodeParms": parms(12, 1, 8, 2)}, png}, 100, "\x01\x02"},
		{"parms-array", Stream{Dict{"Filter": Array{Name("FlateDecode")},
			"DecodeParms": Array{parms(12, 1, 8, 2)}}, png}, 100, "\x01\x02"},
		// Two filters, one parameter dictionary: the second filter gets none.
		{"parms-short", Stream{Dict{"Filter": Array{Name("FlateDecode"), Name("FlateDecode")},
			"DecodeParms": Array{Dict{}}}, deflate(z)}, 100, string(plain)},
	} {
		out, err := decodeStream(c.s, c.limit)
		got := string(out)
		if err != nil {
			got = "error"
		}
		if got != c.want {
			t.Errorf("%s: got %q (%v), want %q", c.name, got, err, c.want)
		}
	}
}
