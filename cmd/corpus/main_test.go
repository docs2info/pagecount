package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParsePages(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{
		{"Title: x\nPages:          12\nEncrypted: no\n", 12},
		{"Syntax Error: junk\nPages: 3\n", 3},
		{"Title: x\n", -1},
		{"Pages: many\n", -1},
		{"", -1},
	} {
		if got := parsePages([]byte(c.in)); got != c.want {
			t.Errorf("parsePages(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestSummarize(t *testing.T) {
	rows := []row{
		{file: "a.pdf", pagecountCount: 3, pdfinfoCount: 3},
		{file: "b.pdf", pagecountCount: -1, pagecountErr: "encrypted", pdfinfoCount: 2},
		{file: "c.pdf", pagecountCount: -1, pagecountErr: "encrypted", pdfinfoCount: -1},
		{file: "d.pdf", pagecountCount: 4, pagecountErr: "count mismatch", pdfinfoCount: 5},
		{file: "e.pdf", pagecountCount: 2, pdfinfoCount: 7},
		{file: "f.pdf", pagecountCount: 2, pdfinfoCount: -1},
	}
	var b strings.Builder
	summarize(&b, rows)
	want := "files\t6\nagree\t1\nrefused\t3\n  2\tencrypted\n  1\tcount mismatch\ndisagree\t2\n" +
		"  file\tpagecount_count\tpagecount_error\tpdfinfo_count\n  e.pdf\t2\t\t7\n  f.pdf\t2\t\t\n"
	if b.String() != want {
		t.Errorf("summary:\n%s\nwant:\n%s", b.String(), want)
	}
}

// TestRun runs a file list over a valid and a junk PDF; it needs pdfinfo on PATH and fails without
// it.
func TestRun(t *testing.T) {
	const pdfinfo = "pdfinfo"
	if out, err := exec.Command(pdfinfo, "-v").CombinedOutput(); err != nil {
		t.Fatalf("pdfinfo required (install poppler-utils): %v\n%s", err, out)
	}
	dir := t.TempDir()
	three, err := os.ReadFile("testdata/three.pdf")
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"sub/three.PDF": three, "junk.pdf": []byte("not a pdf"),
		"unlisted.pdf": three} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries := []entry{{"junk.pdf", sha256Hex([]byte("not a pdf"))}, {"sub/three.PDF", sha256Hex(three)}}
	rows, err := run(dir, entries, pdfinfo, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(rows), rows)
	}
	if r := rows[0]; r.file != "junk.pdf" || !r.refused() || r.pdfinfoCount != -1 {
		t.Errorf("junk.pdf row = %+v", r)
	}
	if r := rows[1]; r.file != "sub/three.PDF" || !r.agree() || r.pagecountCount != 3 {
		t.Errorf("three.PDF row = %+v", r)
	}
	out := filepath.Join(dir, "corpus.tsv")
	if err := writeTSV(out, rows); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(string(b)), "\n"); len(lines) != 3 ||
		lines[0] != "file\tpagecount_count\tpagecount_error\tpdfinfo_count" {
		t.Errorf("tsv:\n%s", b)
	}
}

// TestRunMissingFileFails checks a listed file that does not exist fails run and is named.
func TestRunMissingFileFails(t *testing.T) {
	_, err := run(t.TempDir(), []entry{{"absent.pdf", sha256Hex(nil)}}, "pdfinfo", time.Minute)
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "absent.pdf") {
		t.Fatalf("err %v, want not-exist naming absent.pdf", err)
	}
}

// TestRunChangedByteFails changes one byte of a copy of a listed file and checks run fails naming
// that file and only that file.
func TestRunChangedByteFails(t *testing.T) {
	three, err := os.ReadFile("testdata/three.pdf")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	entries := []entry{{"good.pdf", sha256Hex(three)}, {"changed.pdf", sha256Hex(three)}}
	changed := append([]byte(nil), three...)
	changed[len(changed)/2] ^= 0x01
	for name, b := range map[string][]byte{"good.pdf": three, "changed.pdf": changed} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := verify(dir, entries); err == nil || !strings.Contains(err.Error(), "changed.pdf") ||
		strings.Contains(err.Error(), "good.pdf") {
		t.Fatalf("verify err %v, want sha256 mismatch naming only changed.pdf", err)
	}
	rows, err := run(dir, entries, "pdfinfo", time.Minute)
	if err == nil || !strings.Contains(err.Error(), "changed.pdf: sha256 ") {
		t.Fatalf("run err %v, want sha256 mismatch naming changed.pdf", err)
	}
	if rows != nil {
		t.Errorf("rows %+v, want none", rows)
	}
}

// TestCorpusList checks the checked-in corpus list parses and every listed file under the repo root
// exists with its listed SHA-256.
func TestCorpusList(t *testing.T) {
	root := filepath.Join("..", "..")
	entries, err := readList(filepath.Join(root, corpusList))
	if err != nil {
		t.Fatal(err)
	}
	if err := verify(root, entries); err != nil {
		t.Errorf("%s: %v", corpusList, err)
	}
}

// TestReadList checks blank lines are dropped, paths may hold spaces, and an empty list or a line
// without a valid SHA-256 is an error.
func TestReadList(t *testing.T) {
	p := filepath.Join(t.TempDir(), "list.txt")
	a, c := sha256Hex([]byte("a")), sha256Hex([]byte("c"))
	if err := os.WriteFile(p, []byte("a.pdf "+a+"\n\nb/c d.pdf "+c+"\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readList(p)
	if err != nil || len(got) != 2 || got[0] != (entry{"a.pdf", a}) || got[1] != (entry{"b/c d.pdf", c}) {
		t.Fatalf("readList = %q, %v", got, err)
	}
	for _, bad := range []string{"\n\n", "a.pdf\n", "a.pdf " + strings.ToUpper(a) + "\n",
		"a.pdf " + a[1:] + "\n", " " + a + "\n"} {
		if err := os.WriteFile(p, []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := readList(p); err == nil {
			t.Errorf("readList(%q): no error", bad)
		}
	}
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
