// Copyright © 2026 Peter Williams. All rights reserved.

package compare

// compare_test.go tests Vote, VoteReason, Decision parsing and matching, ReadTable and
// ReadDecisions error handling, and Table.Write round-tripping and control-character rejection.

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestVoteReason(t *testing.T) {
	for _, c := range []struct{ policy, votes, want string }{
		{Refused, "3:3 REFUSED:3 1:1", "tie"},
		{Refused, "REFUSED:4 3:2 0:1", "majority refuses"},
		{"3", "3:5 4:2", "majority counts"},
		{"1", "1:6", "majority counts"},
		{Refused, "REFUSED:3", "majority refuses"},
	} {
		if got := VoteReason(c.policy, c.votes); got != c.want {
			t.Errorf("VoteReason(%q, %q) = %q, want %q", c.policy, c.votes, got, c.want)
		}
	}
}

func TestVote(t *testing.T) {
	tb, err := ReadTable(strings.NewReader("file\tsha256\ttool\tversion\tresult\n" +
		"a\tx\tpagecount\tv\t9\na\tx\tp\tv\t3\na\tx\tq\tv\t3\na\tx\tr\tv\tREFUSED\n" +
		"b\tx\tpagecount\tv\t1\nb\tx\tp\tv\t2\nb\tx\tq\tv\tREFUSED\nb\tx\tr\tv\tERROR\n" +
		"c\tx\tpagecount\tv\t1\nc\tx\tp\tv\tERROR\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		file, policy, votes string
		distinct            int
	}{
		{"a", "3", "3:2 REFUSED:1", 2},     // pagecount is not a vote
		{"b", Refused, "2:1 REFUSED:1", 2}, // tie; ERROR is not a vote
		{"c", Refused, "", 0},              // no votes
	} {
		p, v, d := tb.Vote(c.file)
		if p != c.policy || v != c.votes || d != c.distinct {
			t.Errorf("%s: got %s, %q, %d; want %s, %q, %d", c.file, p, v, d, c.policy, c.votes,
				c.distinct)
		}
	}
}

func TestDecision(t *testing.T) {
	d, err := ReadDecisions(strings.NewReader("file\tdecision\treason\na\tcount 2\tx y\nb\trefuse\tz\n"))
	if err != nil {
		t.Fatal(err)
	}
	if a := d["a"]; a.String() != "count 2" || a.Reason != "x y" || !a.Matches("2") || a.Matches(Refused) {
		t.Errorf("a: %+v", a)
	}
	if b := d["b"]; b.String() != "refuse" || !b.Matches(Refused) || b.Matches("0") {
		t.Errorf("b: %+v", b)
	}
}

func TestReadErrors(t *testing.T) {
	for _, in := range []string{
		"",
		"file\tsha256\ttool\tversion\tresult\na\tx\tpagecount\tv\n",
		"file\tsha256\ttool\tversion\tresult\na\tx\tpagecount\tv\tmaybe\n",
		"file\tsha256\ttool\tversion\tresult\na\tx\tpagecount\tv\t1\na\tx\tpagecount\tv\t1\n",
		"file\tsha256\ttool\tversion\tresult\na\tx\tgs\tv\t1\n",
	} {
		if _, err := ReadTable(strings.NewReader(in)); err == nil {
			t.Errorf("no error for %q", in)
		}
	}
	for _, in := range []string{
		"file\tdecision\n",
		"file\tdecision\treason\na\tmaybe\tx\n",
		"file\tdecision\treason\na\tcount -1\tx\n",
		"file\tdecision\treason\na\tcount 3\t \n",
		"file\tdecision\treason\na\trefuse\tx\na\trefuse\ty\n",
	} {
		if _, err := ReadDecisions(strings.NewReader(in)); err == nil {
			t.Errorf("no error for %q", in)
		}
	}
}

// TestWriteRoundTrip checks ReadTable reads back what Write wrote, and that Write keeps Table
// order, not sorted order.
func TestWriteRoundTrip(t *testing.T) {
	want := &Table{
		Files: []string{"b.pdf", "a.pdf"},
		Tools: []string{"pagecount", "qpdf", "gs"},
		Results: map[string]map[string]string{
			"b.pdf": {"pagecount": "3", "qpdf": Refused, "gs": Failed},
			"a.pdf": {"pagecount": Refused, "qpdf": "0"}, // no gs row
		},
		SHA256:  map[string]string{"b.pdf": "bb", "a.pdf": "aa"},
		Version: map[string]string{"pagecount": "abc1234", "qpdf": "qpdf 12.0", "gs": "10.06.0"},
	}
	var b bytes.Buffer
	if err := want.Write(&b); err != nil {
		t.Fatal(err)
	}
	if first := strings.SplitN(b.String(), "\n", 3)[1]; first != "b.pdf\tbb\tpagecount\tabc1234\t3" {
		t.Errorf("first row %q", first)
	}
	got, err := ReadTable(&b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip:\ngot  %+v\nwant %+v", got, want)
	}
}

// TestWriteRejectsLineBreak checks Write refuses a field that would split a row, and writes nothing.
func TestWriteRejectsLineBreak(t *testing.T) {
	for _, file := range []string{"a\tb.pdf", "a\nb.pdf", "a\rb.pdf"} {
		tb := &Table{Files: []string{file}, Tools: []string{"pagecount"},
			Results: map[string]map[string]string{file: {"pagecount": "1"}}}
		var b bytes.Buffer
		if err := tb.Write(&b); err == nil || b.Len() != 0 {
			t.Errorf("%q: err %v, wrote %d bytes", file, err, b.Len())
		}
	}
}
