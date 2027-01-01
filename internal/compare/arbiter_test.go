// Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

package compare

// arbiter_test.go holds ReadArbiter to its format: counts and "unknown" parse, a test123 count is
// taken from the note only for an unknown file, and malformed input is an error.

import (
	"strings"
	"testing"
)

func TestReadArbiter(t *testing.T) {
	in := "sha256\tpages\tmethod\tnote\n" +
		"aa\t5\txref\t\n" +
		"bb\tunknown\tnone\tencrypted; with user password \"test123\" the xref walk gives 2\n" +
		"cc\tunknown\tnone\tno /Pages\n"
	a, err := ReadArbiter(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Count{
		"aa": {Pages: 5, Test123: -1, Method: "xref"},
		"bb": {Pages: -1, Test123: 2, Method: "none",
			Note: "encrypted; with user password \"test123\" the xref walk gives 2"},
		"cc": {Pages: -1, Test123: -1, Method: "none", Note: "no /Pages"},
	}
	if len(a) != len(want) {
		t.Fatalf("got %d rows, want %d", len(a), len(want))
	}
	for k, w := range want {
		if a[k] != w {
			t.Errorf("%s: got %+v, want %+v", k, a[k], w)
		}
	}
}

func TestReadArbiterErrors(t *testing.T) {
	const h = "sha256\tpages\tmethod\tnote\n"
	for name, in := range map[string]string{
		"no header": "aa\t5\txref\t\n",
		"columns":   h + "aa\t5\txref\n",
		"pages":     h + "aa\tfive\txref\t\n",
		"negative":  h + "aa\t-1\txref\t\n",
		"duplicate": h + "aa\t5\txref\t\naa\t6\txref\t\n",
	} {
		if _, err := ReadArbiter(strings.NewReader(in)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
