// Copyright © 2026 Peter Williams. All rights reserved.

package pdf

// lexer_test.go pins each token form the lexer reads to its exact decoded value: literal-string
// escapes, nesting and line endings, hex digits at the edges of each range, number syntax, and
// the token that follows. A mutation check found these edges untested.

import (
	"fmt"
	"testing"
)

// tokText formats t for comparison: kind, then the decoded text or the number.
func tokText(t token) string {
	switch t.kind {
	case tokNumber:
		return fmt.Sprintf("number %v int=%v", t.num, t.isInt)
	case tokString:
		return fmt.Sprintf("string %q", t.s)
	case tokName:
		return fmt.Sprintf("name %q", t.s)
	case tokKeyword:
		return fmt.Sprintf("keyword %q", t.s)
	}
	return fmt.Sprintf("kind %d", t.kind)
}

func TestLexerTokens(t *testing.T) {
	for _, c := range []struct{ in, first, second string }{
		{"(a(b)c) x", `string "a(b)c"`, `keyword "x"`},
		{`(\n\r\t\b\f) x`, `string "\n\r\t\b\f"`, `keyword "x"`},
		{"(a\r\nb) x", `string "a\nb"`, `keyword "x"`},
		{"(a\rb) x", `string "a\nb"`, `keyword "x"`},
		{"(a\\\r\nb) x", `string "ab"`, `keyword "x"`},
		{"(a\\\rb) x", `string "ab"`, `keyword "x"`},
		{"(a\\\nb) x", `string "ab"`, `keyword "x"`},
		{`(\101\1011\18\7\0) x`, `string "AA1\x018\a\x00"`, `keyword "x"`},
		{`(\8\() x`, `string "8("`, `keyword "x"`},
		{"<09afAF> x", `string "\t\xaf\xaf"`, `keyword "x"`},
		{"<1> x", `string "\x10"`, `keyword "x"`},
		{"<> x", `string ""`, `keyword "x"`},
		{"+3 x", "number 3 int=true", `keyword "x"`},
		{"-3.5 x", "number -3.5 int=false", `keyword "x"`},
		{".5 5.", "number 0.5 int=false", "number 5 int=false"},
		{"0 9", "number 0 int=true", "number 9 int=true"},
		{". +", `keyword "."`, `keyword "+"`},
		{"1.2.3 -", `keyword "1.2.3"`, `keyword "-"`},
		{"%c\r/A /B", `name "A"`, `name "B"`},
		{"%c\n/A%d\n/B", `name "A"`, `name "B"`},
		{"/A#4a#4A /#", `name "AJJ"`, `name "#"`},
		{"<< >>", "kind 7", "kind 8"},
		{"[ ]", "kind 5", "kind 6"},
	} {
		l := &lexer{b: []byte(c.in)}
		var got [2]string
		for i := range got {
			tk, err := l.next()
			if err != nil {
				got[i] = "error " + err.Error()
			} else {
				got[i] = tokText(tk)
			}
		}
		if got[0] != c.first || got[1] != c.second {
			t.Errorf("%q: got %s, %s; want %s, %s", c.in, got[0], got[1], c.first, c.second)
		}
	}
	for _, in := range []string{`(\`, "(ab", "<41", "<:>", "<`>", "<g>", "<@>", "<G>", ")", "{",
		">", "<"} {
		if tk, err := (&lexer{b: []byte(in)}).next(); err == nil {
			t.Errorf("%q: got %s, want error", in, tokText(tk))
		}
	}
	if tk, err := (&lexer{b: []byte("  ")}).next(); err != nil || tk.kind != tokEOF {
		t.Errorf("blank: got %s, %v; want EOF", tokText(tk), err)
	}
}

func TestExpect(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"0", 0, true}, {"7", 7, true}, {"9007199254740992", 1 << 53, true},
		{"-1", 0, false}, {"1.0", 0, false}, {"18014398509481984", 0, false}, {"x", 0, false},
		{"(", 0, false},
	} {
		n, err := (&lexer{b: []byte(c.in)}).expectInt()
		if (err == nil) != c.ok || n != c.want {
			t.Errorf("expectInt(%q) = %d, %v; want %d, ok=%v", c.in, n, err, c.want, c.ok)
		}
	}
	for _, c := range []struct {
		in string
		ok bool
	}{{"obj", true}, {"endobj", false}, {"/obj", false}, {"(", false}} {
		if err := (&lexer{b: []byte(c.in)}).expectKeyword("obj"); (err == nil) != c.ok {
			t.Errorf("expectKeyword(%q, obj) = %v; want ok=%v", c.in, err, c.ok)
		}
	}
}
