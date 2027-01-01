// Copyright © 2026 Peter Williams. All rights reserved.

//go:build tools

package main

// tools_test.go runs the installed comparison tools end to end against three.pdf and a non-PDF,
// checking discover, run, versions.txt output, and the pdfium version and classifier.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/docs2info/pagecount/internal/compare"
)

// TestReferenceTools checks that every comparison tool is installed and counts three.pdf as
// 3 pages. Run it with `go test -tags tools ./cmd/compare` first when any result looks wrong.
func TestReferenceTools(t *testing.T) {
	pc := filepath.Join(t.TempDir(), "pagecount")
	cmd := exec.Command("go", "build", "-o", pc, "github.com/docs2info/pagecount")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build pagecount: %v\n%s", err, out)
	}
	tools, err := discover(pc, "working tree", filepath.Join("..", "..", pdfjsDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range tools {
		result, stdout, stderr := tl.runOutput("testdata/three.pdf", time.Minute)
		line := tl.name + "\t" + tl.bin + "\t" + tl.version + "\t" + result
		if tl.lib != "" {
			line += "\t" + tl.lib
		}
		t.Log(line)
		if result != "3" {
			t.Fatalf("%s (%s) on three.pdf: got %s, want 3\nstdout:\n%s\nstderr:\n%s",
				tl.name, tl.version, result, stdout, stderr)
		}
	}
	if got, want := names(tools), strings.Join(compare.ToolNames, ","); got != want {
		t.Fatalf("discover %s, compare.ToolNames %s", got, want)
	}
}

// TestRun builds pagecount, runs compare on three.pdf and a non-PDF, and checks every tool returns
// 3 for the first and no count for the second. Needs go and every comparison tool; a missing one
// fails.
func TestRun(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "pagecount")
	cmd := exec.Command("go", "build", "-o", bin, "github.com/docs2info/pagecount")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	three, err := filepath.Abs("testdata/three.pdf")
	if err != nil {
		t.Fatal(err)
	}
	junk := filepath.Join(dir, "junk.pdf")
	list := filepath.Join(dir, "files.txt")
	if err := os.WriteFile(junk, []byte("not a pdf\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(list, []byte(three+"\n"+junk+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, versions := filepath.Join(dir, "c.tsv"), filepath.Join(dir, "v.txt")
	pdfjs := filepath.Join("..", "..", pdfjsDir)
	if err := run(list, out, versions, bin, "test", pdfjs, time.Minute); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if lines[0] != "file\tsha256\ttool\tversion\tresult" {
		t.Fatalf("header %q", lines[0])
	}
	want := compare.ToolNames
	if n := len(lines) - 1; n != len(want)*2 {
		t.Errorf("%d data rows, want %d tools × 2 files = %d", n, len(want), len(want)*2)
	}
	seen := map[string]bool{}
	pc := 0
	for _, l := range lines[1:] {
		c := strings.Split(l, "\t")
		if len(c) != 5 {
			t.Fatalf("row %q", l)
		}
		seen[c[2]] = true
		if c[2] == "pagecount" {
			pc++
		}
		switch {
		case c[0] == three && c[4] != "3":
			t.Errorf("%s on three.pdf: %s", c[2], c[4])
		case c[0] == junk && (c[4] != refused && c[4] != failed):
			t.Errorf("%s on junk: %s", c[2], c[4])
		}
	}
	if pc != 2 {
		t.Errorf("%d pagecount rows, want 2", pc)
	}
	got := make([]string, 0, len(seen))
	for name := range seen {
		got = append(got, name)
	}
	slices.Sort(got)
	sorted := slices.Sorted(slices.Values(want))
	if !slices.Equal(got, sorted) {
		t.Errorf("tools in TSV %v, want compare.ToolNames %v", got, sorted)
	}
	v, err := os.ReadFile(versions)
	if err != nil || !strings.HasPrefix(string(v), "pagecount\ttest\n") {
		t.Errorf("versions.txt: %q, %v", v, err)
	}
	t.Logf("versions.txt:\n%s", v)
}

// TestPdfium checks the pdfium classifier and version string. Needs pypdfium2; without it, it
// fails.
func TestPdfium(t *testing.T) {
	tl, err := pdfiumTool()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tl.version, "pypdfium2 ") || !strings.Contains(tl.version, "(pdfium ") {
		t.Errorf("version %q", tl.version)
	}
	cases := []struct {
		exit   int
		stdout string
		want   string
	}{
		{0, "3\n", "3"},
		{0, "", failed},
		{2, "", refused},
		{1, "", failed},
	}
	for _, c := range cases {
		if got := tl.classify(c.exit, []byte(c.stdout), nil); got != c.want {
			t.Errorf("exit %d %q: got %s, want %s", c.exit, c.stdout, got, c.want)
		}
	}
}
