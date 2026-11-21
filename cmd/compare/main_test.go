package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/docs2info/pagecount/internal/compare"
)

func cli(t *testing.T, name string) cliTool {
	t.Helper()
	for _, c := range cliTools {
		if c.name == name {
			return c
		}
	}
	t.Fatalf("no tool %s", name)
	return cliTool{}
}

// TestReferenceTools checks that every comparison tool is installed and counts three.pdf as 3 pages.
// Run it first when any result looks wrong.
func TestReferenceTools(t *testing.T) {
	pc := filepath.Join(t.TempDir(), "pagecount")
	if out, err := exec.Command("go", "build", "-o", pc, "github.com/docs2info/pagecount").CombinedOutput(); err != nil {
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

// TestClassify feeds each tool's parser output captured from (or documented for) that tool.
func TestClassify(t *testing.T) {
	cases := []struct {
		tool   string
		exit   int
		stdout string
		stderr string
		want   string
	}{
		{"pdfinfo", 0, "Producer:        x\nPages:           3\nEncrypted:       no\n", "", "3"},
		{"pdfinfo", 0, "Producer:        x\n", "", failed},
		{"pdfinfo", 99, "", "Command Line Error: Wrong page range given", refused},
		{"pdfinfo", 1, "", "Syntax Error: Couldn't read xref table", refused},
		{"pdfinfo", 7, "", "", failed},
		{"mutool", 0, "PDF-1.7\nPages: 12\n", "", "12"},
		{"mutool", 1, "", "mutool: error: cannot open document", refused},
		{"qpdf", 0, "5\n", "", "5"},
		{"qpdf", 3, "5\n", "WARNING: file is damaged", "5"},
		{"qpdf", 2, "", "qpdf: invalid password", refused},
		{"pdfcpu", 0, "         Page count: 7\n", "", "7"},
		{"pdfcpu", 1, "", "pdfcpu: error", refused},
		{"gs", 0, "4\n", "", "4"},
		{"gs", 0, "   **** Error: Couldn't initialise file.\n               Output may be incorrect.\n0\n",
			"", refused},
		{"gs", 1, "", "GPL Ghostscript 10.06.0: Unrecoverable error, exit code 1", refused},
		{"gs", 0, "", "", failed},
	}
	for _, c := range cases {
		if got := cli(t, c.tool).classify(c.exit, []byte(c.stdout), []byte(c.stderr)); got != c.want {
			t.Errorf("%s exit %d stdout %q: got %s, want %s", c.tool, c.exit, c.stdout, got, c.want)
		}
	}
}

func TestPagecountClassify(t *testing.T) {
	cases := []struct {
		exit   int
		stdout string
		want   string
	}{
		{0, "three.pdf: 3 pages\n", "3"},
		{0, "a: b.pdf: 10 pages\n", "10"},
		{0, "garbage\n", failed},
		{2, "", refused},
		{1, "", failed},
	}
	for _, c := range cases {
		if got := pagecountClassify(c.exit, []byte(c.stdout), nil); got != c.want {
			t.Errorf("exit %d %q: got %s, want %s", c.exit, c.stdout, got, c.want)
		}
	}
}

func TestHelpers(t *testing.T) {
	if got := psString(`a(b)\c.pdf`); got != `a\(b\)\\c.pdf` {
		t.Errorf("psString: %s", got)
	}
	if got := pkgVersion([]byte(`{"name":"pdfjs-dist","version":"6.5.438"}`)); got != "6.5.438" {
		t.Errorf("pkgVersion: %s", got)
	}
	if got := pkgVersion([]byte(`not json`)); got != "unknown" {
		t.Errorf("pkgVersion garbage: %s", got)
	}
	if got := lastInt([]byte("")); got != failed {
		t.Errorf("lastInt empty: %s", got)
	}
	if got := intOrError("-1"); got != failed {
		t.Errorf("intOrError negative: %s", got)
	}
	if got := clean("a\tb\nc"); got != "a b c" {
		t.Errorf("clean: %q", got)
	}
}

func TestReadList(t *testing.T) {
	p := filepath.Join(t.TempDir(), "l")
	if err := os.WriteFile(p, []byte("a.pdf\r\n\nb.pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readList(p)
	if err != nil || strings.Join(got, ",") != "a.pdf,b.pdf" {
		t.Fatalf("got %v, %v", got, err)
	}
	if err := os.WriteFile(p, []byte("\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readList(p); err == nil {
		t.Fatal("empty list: no error")
	}
}

// TestRun builds pagecount, runs compare on three.pdf and a non-PDF, and checks every tool returns 3
// for the first and no count for the second. Needs go and every comparison tool; a missing one fails.
func TestRun(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "pagecount")
	if out, err := exec.Command("go", "build", "-o", bin, "github.com/docs2info/pagecount").CombinedOutput(); err != nil {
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
	if err := run(list, out, versions, bin, "test", filepath.Join("..", "..", pdfjsDir), time.Minute); err != nil {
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

// TestPdfium checks the pdfium classifier and version string. Needs pypdfium2; without it, it fails.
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

// fakeTools writes a stub for every program discover probes into a new directory, minus omit, and a
// pdfjs-dist directory. It returns both. Each stub prints a version line and exits 0.
func fakeTools(t *testing.T, omit string) (bin, pdfjs string) {
	t.Helper()
	bin, pdfjs = t.TempDir(), t.TempDir()
	for _, name := range []string{"pdfinfo", "mutool", "qpdf", "pdfcpu", "gs", "node", "python3"} {
		if name == omit {
			continue
		}
		script := "#!/bin/sh\necho " + name + " 1.0\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mjs := filepath.Join(pdfjs, "legacy", "build", "pdf.mjs")
	if err := os.MkdirAll(filepath.Dir(mjs), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, b := range map[string]string{mjs: "", filepath.Join(pdfjs, "package.json"): `{"version":"1.0"}`} {
		if err := os.WriteFile(p, []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return bin, pdfjs
}

func names(tools []tool) string {
	var n []string
	for _, t := range tools {
		n = append(n, t.name)
	}
	return strings.Join(n, ",")
}

// TestDiscoverMissingToolFails checks discover refuses a PATH without qpdf and names only qpdf.
func TestDiscoverMissingToolFails(t *testing.T) {
	bin, pdfjs := fakeTools(t, "qpdf")
	t.Setenv("PATH", bin)

	tools, err := discover("pagecount", "test", pdfjs)
	var missing missingError
	if !errors.As(err, &missing) {
		t.Fatalf("got tools %s, err %v; want missingError", names(tools), err)
	}
	if len(missing) != 1 || missing[0].name != "qpdf" || !strings.Contains(err.Error(), "qpdf") {
		t.Fatalf("err %v, want only qpdf missing", err)
	}
}

// TestDiscoverAllPresent checks discover returns every tool, in TSV order, when all can run.
func TestDiscoverAllPresent(t *testing.T) {
	bin, pdfjs := fakeTools(t, "")
	t.Setenv("PATH", bin)
	tools, err := discover("pagecount", "test", pdfjs)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(tools), strings.Join(compare.ToolNames, ","); got != want {
		t.Errorf("tools %s, want %s", got, want)
	}
}

// TestDiscoverListsEveryMissingTool checks every absent tool is named, not just the first.
func TestDiscoverListsEveryMissingTool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := discover("pagecount", "test", t.TempDir())
	var missing missingError
	if !errors.As(err, &missing) {
		t.Fatalf("got %v, want missingError", err)
	}
	var got []string
	for _, m := range missing {
		got = append(got, m.name)
	}
	want := "pdfinfo,mutool,qpdf,pdfcpu,gs,pdf.js,pdfium"
	if strings.Join(got, ",") != want {
		t.Errorf("missing %v, want %s", got, want)
	}
}

// TestWriteVersions checks each tool is written as one NAME<TAB>VERSION line.
func TestWriteVersions(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v.txt")
	if err := writeVersions(p, []tool{{name: "pagecount", version: "abc"},
		{name: "qpdf", version: "q\t1"}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := "pagecount\tabc\nqpdf\tq 1\n"; string(b) != want {
		t.Errorf("got %q, want %q", b, want)
	}
}

// TestPdfjsMissingNamesInstall checks a missing pdfjs-dist names the directory and the install
// command.
func TestPdfjsMissingNamesInstall(t *testing.T) {
	bin, _ := fakeTools(t, "")
	t.Setenv("PATH", bin)
	dir := filepath.Join(t.TempDir(), "pdfjs-dist")
	_, err := pdfjsTool(dir)
	if err == nil || !strings.Contains(err.Error(), dir) ||
		!strings.Contains(err.Error(), "cd replication && npm install") {
		t.Fatalf("err %v, want it to name %s and the npm install command", err, dir)
	}
}

// shTool returns a tool named name, at version, that prints out through sh and is classified by
// lastInt.
func shTool(name, version, out string) tool {
	return tool{name: name, bin: "sh", version: version,
		args:     func(string) []string { return []string{"-c", "echo " + out} },
		classify: func(_ int, stdout, _ []byte) string { return lastInt(stdout) }}
}

// TestRunAllRoundTrip checks the Table runAll builds survives Write and ReadTable unchanged, with
// file and version cleaned of tabs.
func TestRunAllRoundTrip(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b\tc.pdf")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte(p), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tools := []tool{shTool("pagecount", "v\t1", "3"), shTool("qpdf", "q", "x")}
	want, err := runAll([]string{b, a}, tools, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if want.Files[0] != clean(b) || want.Version["pagecount"] != "v 1" ||
		want.Results[clean(b)]["pagecount"] != "3" || want.Results[a]["qpdf"] != failed {
		t.Fatalf("runAll: %+v", want)
	}
	var buf bytes.Buffer
	if err := want.Write(&buf); err != nil {
		t.Fatal(err)
	}
	got, err := compare.ReadTable(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip:\ngot  %+v\nwant %+v", got, want)
	}
}

// TestRunAllDuplicate checks a file listed twice is an error.
func TestRunAllDuplicate(t *testing.T) {
	if _, err := runAll([]string{"testdata/three.pdf", "testdata/three.pdf"},
		[]tool{shTool("pagecount", "v", "3")}, time.Minute); err == nil ||
		!strings.Contains(err.Error(), "twice") {
		t.Fatalf("err %v, want a duplicate error", err)
	}
}
