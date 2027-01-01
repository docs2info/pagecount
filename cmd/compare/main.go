// Copyright © 2026 Peter Williams. All rights reserved.

package main

// compare runs eight PDF tools on each file in a list and writes one row per file and tool, the
// rows of replication/compare.tsv, under the header
//
//	file  sha256  tool  version  result
//
// The tools are compare.ToolNames: pagecount, pdfinfo, mutool, qpdf, pdfcpu, gs, pdf.js and
// pdfium. The tool column names the tool that produced the row and version its version. pagecount
// is the binary given; pdfinfo, mutool, qpdf, pdfcpu and gs are found on PATH; pdf.js runs under
// node from replication/node_modules/pdfjs-dist under the current directory (cd replication && npm
// install); pdfium runs through pypdfium2 under python3. Acrobat is not in the set: it has no
// command-line page count. result is a page count, REFUSED (the tool declined with a documented
// error exit or message) or ERROR (the tool crashed, timed out, or exited cleanly without a count).
//
// A tool that cannot run is an error, not a skip: compare lists each such tool with the reason,
// writes nothing and exits 1.
//
//	go run ./cmd/compare -pagecount BIN [-pagecount-version REV] [-o compare.tsv]
//	    [-versions versions.txt] [-timeout 1m] FILELIST
//
// FILELIST holds one path per line.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/docs2info/pagecount/internal/compare"
)

// Result values other than a count.
const (
	refused = compare.Refused
	failed  = compare.Failed
)

// tool is one comparable program. args builds the command line for a file; classify maps a clean
// run (the process exited, with any status) to a result.
type tool struct {
	name     string
	bin      string
	version  string
	lib      string // library directory bin loads to do the counting; "" when bin is the tool
	args     func(file string) []string
	classify func(exit int, stdout, stderr []byte) string
}

// missingTool is a tool in the comparison set that cannot run, with the reason.
type missingTool struct{ name, reason string }

// missingError lists every tool in the comparison set that cannot run.
type missingError []missingTool

func (m missingError) Error() string {
	var b strings.Builder
	b.WriteString("comparison tools cannot run (install them):")
	for _, t := range m {
		fmt.Fprintf(&b, "\n  %s: %s", t.name, t.reason)
	}
	return b.String()
}

const usage = "usage: compare -pagecount BIN [-pagecount-version REV] [-o compare.tsv] " +
	"[-versions versions.txt] [-timeout 1m] FILELIST"

// pdfjsDir is the pdfjs-dist package directory that replication/package.json installs, relative
// to the repo root.
const pdfjsDir = "replication/node_modules/pdfjs-dist"

func main() {
	var out, versions, pagecount, pagecountVersion string
	var timeout time.Duration
	flag.StringVar(&out, "o", "compare.tsv", "TSV output path")
	flag.StringVar(&versions, "versions", "versions.txt", "tool versions output path")
	flag.StringVar(&pagecount, "pagecount", "", "pagecount binary to run (required)")
	flag.StringVar(&pagecountVersion, "pagecount-version", "unknown",
		"version recorded for pagecount, e.g. the commit it was built from")
	flag.DurationVar(&timeout, "timeout", time.Minute, "per-tool, per-file timeout")
	flag.Parse()
	if flag.NArg() != 1 || pagecount == "" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(flag.Arg(0), out, versions, pagecount, pagecountVersion, pdfjsDir, timeout); err != nil {
		fmt.Fprintln(os.Stderr, "compare:", err)
		os.Exit(1)
	}
}

func run(list, out, versions, pagecount, pagecountVersion, pdfjs string,
	timeout time.Duration,
) error {
	files, err := readList(list)
	if err != nil {
		return err
	}
	pc, err := exec.LookPath(pagecount)
	if err != nil {
		return fmt.Errorf("pagecount binary: %w", err)
	}
	tools, err := discover(pc, pagecountVersion, pdfjs)
	if err != nil {
		return err
	}
	if err := writeVersions(versions, tools); err != nil {
		return err
	}
	f, err := os.Create(out) // before the run, so a bad path fails before hours of tool runs
	if err != nil {
		return fmt.Errorf("create %s: %w", out, err)
	}
	t, err := runAll(files, tools, timeout)
	if err == nil {
		err = t.Write(f)
	}
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("close %s: %w", out, cerr)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", out, err)
	}
	return nil
}

// runAll runs every tool in tools on every file in files and returns the results as a Table, files
// and tools in the given order, with each file's SHA-256 and each tool's version. Tabs and line
// breaks in file names and versions become spaces. It returns an error if a file cannot be hashed
// or appears twice.
func runAll(files []string, tools []tool, timeout time.Duration) (*compare.Table, error) {
	t := &compare.Table{Results: map[string]map[string]string{}, SHA256: map[string]string{},
		Version: map[string]string{}}
	for _, tl := range tools {
		t.Tools = append(t.Tools, tl.name)
		t.Version[tl.name] = clean(tl.version)
	}
	for i, file := range files {
		sum, err := fileSHA256(file)
		if err != nil {
			return nil, err
		}
		key := clean(file)
		if _, dup := t.Results[key]; dup {
			return nil, fmt.Errorf("file list: %s appears twice", key)
		}
		fmt.Fprintf(os.Stderr, "%d/%d\t%s\n", i+1, len(files), file)
		t.Files = append(t.Files, key)
		t.SHA256[key] = sum
		t.Results[key] = map[string]string{}
		for _, tl := range tools {
			t.Results[key][tl.name] = tl.run(file, timeout)
		}
	}
	return t, nil
}

func readList(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("file list: %w", err)
	}
	var files []string
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimRight(line, "\r"); line != "" {
			files = append(files, line)
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("file list %s: no files", path)
	}
	return files, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("hash: %w", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// run executes t on file. A timeout, a signal, or a failure to start is ERROR; otherwise the exit
// status and output go to classify.
func (t tool) run(file string, timeout time.Duration) string {
	result, _, _ := t.runOutput(file, timeout)
	return result
}

// runOutput executes t on file and returns run's result with the raw stdout and stderr of that run.
func (t tool) runOutput(file string, timeout time.Duration) (result string, stdout, stderr []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, t.bin, t.args(file)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if ctx.Err() != nil {
		return failed, out.Bytes(), errb.Bytes()
	}
	exit := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() < 0 { // not started, or killed by a signal
			return failed, out.Bytes(), errb.Bytes()
		}
		exit = ee.ExitCode()
	}
	return t.classify(exit, out.Bytes(), errb.Bytes()), out.Bytes(), errb.Bytes()
}

// discover returns pagecount (bin pagecount, version pagecountVersion) and every other tool in
// compare.ToolNames, in that order. pdfjs is the pdfjs-dist package directory. If any tool cannot
// run, it returns a missingError naming each such tool and why.
func discover(pagecount, pagecountVersion, pdfjs string) ([]tool, error) {
	// pdf.js and pdfium are libraries with no command-line program of their own, so they are not
	// cliTools: each runs a script under an interpreter and has its own probe.
	probes := map[string]func() (tool, error){
		"pdf.js": func() (tool, error) { return pdfjsTool(pdfjs) },
		"pdfium": pdfiumTool,
	}
	for _, c := range cliTools {
		probes[c.name] = c.probe
	}
	if compare.ToolNames[0] != "pagecount" {
		return nil, fmt.Errorf("comparison set starts with %s, want pagecount", compare.ToolNames[0])
	}
	tools := []tool{{name: "pagecount", bin: pagecount, version: pagecountVersion,
		args: pagecountArgs, classify: pagecountClassify}}
	var missing missingError
	for _, name := range compare.ToolNames[1:] {
		probe, ok := probes[name]
		if !ok {
			missing = append(missing, missingTool{name, "no probe for this tool in compare"})
			continue
		}
		t, err := probe()
		if err != nil {
			missing = append(missing, missingTool{name, err.Error()})
			continue
		}
		tools = append(tools, t)
	}
	if len(missing) > 0 {
		return nil, missing
	}
	return tools, nil
}

// cliTool is a comparable tool with its own command-line program.
type cliTool struct {
	name, bin string
	versionOf func(bin string) (string, error)
	args      func(file string) []string
	classify  func(exit int, stdout, stderr []byte) string
}

// probe returns c as a tool with its resolved binary and version, or why it cannot run.
func (c cliTool) probe() (tool, error) {
	bin, err := exec.LookPath(c.bin)
	if err != nil {
		return tool{}, err
	}
	v, err := c.versionOf(bin)
	if err != nil {
		return tool{}, fmt.Errorf("version query failed: %w", err)
	}
	return tool{name: c.name, bin: bin, version: v, args: c.args, classify: c.classify}, nil
}

var cliTools = []cliTool{
	// pdfinfo (poppler): `pdfinfo FILE`. Count: the "Pages:" line on a zero exit. pdfinfo(1)
	// documents exit codes 1 (opening the PDF), 2 (output file), 3 (permissions), 99 (other); it
	// exits 99 when it finds no pages ("Wrong page range given"). Those are REFUSED.
	{name: "pdfinfo", bin: "pdfinfo",
		versionOf: func(bin string) (string, error) { return firstLine(bin, "-v") },
		args:      func(file string) []string { return []string{file} },
		classify: func(exit int, stdout, _ []byte) string {
			switch exit {
			case 0:
				return countAfter(stdout, "Pages:")
			case 1, 2, 3, 99:
				return refused
			}
			return failed
		}},
	// mutool (MuPDF): `mutool info FILE`. Count: the "Pages:" line on a zero exit; mutool exits 1
	// on error ("mutool: error: …"), which is REFUSED. `mutool show FILE trailer/Root/Pages/Count`
	// was not used: it prints the /Count entry, not MuPDF's page count.
	{name: "mutool", bin: "mutool",
		versionOf: func(bin string) (string, error) { return firstLine(bin, "-v") },
		args:      func(file string) []string { return []string{"info", file} },
		classify: func(exit int, stdout, _ []byte) string {
			switch exit {
			case 0:
				return countAfter(stdout, "Pages:")
			case 1:
				return refused
			}
			return failed
		}},
	// qpdf: `qpdf --show-npages FILE`. Count: the integer on stdout. qpdf exits 0 on success, 3
	// on success with warnings (count kept), 2 on error (REFUSED).
	{name: "qpdf", bin: "qpdf",
		versionOf: func(bin string) (string, error) { return firstLine(bin, "--version") },
		args:      func(file string) []string { return []string{"--show-npages", file} },
		classify: func(exit int, stdout, _ []byte) string {
			switch exit {
			case 0, 3:
				return lastInt(stdout)
			case 2:
				return refused
			}
			return failed
		}},
	// pdfcpu: `pdfcpu info FILE`. Count: the "Page count:" line on a zero exit; pdfcpu exits 1 on
	// error, which is REFUSED.
	{name: "pdfcpu", bin: "pdfcpu",
		versionOf: func(bin string) (string, error) { return firstLine(bin, "version") },
		args:      func(file string) []string { return []string{"info", file} },
		classify: func(exit int, stdout, _ []byte) string {
			switch exit {
			case 0:
				return countAfter(stdout, "Page count:")
			case 1:
				return refused
			}
			return failed
		}},
	// gs (Ghostscript): `gs -q -dNODISPLAY -dSAFER --permit-file-read=FILE -c "(FILE) (r) file
	// runpdfbegin pdfpagecount = quit"`. -dSAFER with a read permit for the one file replaces the
	// -dNOSAFER often quoted for this idiom; the count is the same. Count: the last stdout line. gs
	// prints "**** Error: Couldn't initialise file." and then 0 when it cannot open the PDF; that is
	// REFUSED, as is a non-zero exit ("Unrecoverable error").
	{name: "gs", bin: "gs",
		versionOf: func(bin string) (string, error) { return firstLine(bin, "--version") },
		args: func(file string) []string {
			return []string{"-q", "-dNODISPLAY", "-dSAFER", "--permit-file-read=" + file, "-c",
				"(" + psString(file) + ") (r) file runpdfbegin pdfpagecount = quit"}
		},
		classify: func(exit int, stdout, stderr []byte) string {
			if exit != 0 || bytes.Contains(stdout, []byte("Couldn't initialise file")) ||
				bytes.Contains(stderr, []byte("Couldn't initialise file")) {
				return refused
			}
			return lastInt(stdout)
		}},
}

// pdfjsScript loads pdf.js from argv[1] and prints numPages for argv[2]. A rejection from
// getDocument (InvalidPDFException, PasswordException, …) is pdf.js declining: exit 2, REFUSED.
const pdfjsScript = `
import { readFileSync } from "node:fs";
const [, mod, file] = process.argv;
const { getDocument } = await import(mod);
const task = getDocument({ data: new Uint8Array(readFileSync(file)), verbosity: 0 });
let doc;
try {
  doc = await task.promise;
} catch (e) {
  console.error(String(e));
  process.exit(2);
}
console.log(doc.numPages);
await task.destroy();
`

// pdfjsTool returns pdf.js loaded from the pdfjs-dist package directory dir and run by node, or why
// it cannot run. pdf.js has no CLI of its own:
// `node --input-type=module -e SCRIPT pdf.mjs FILE`, with SCRIPT as pdfjsScript. Count: the
// integer on stdout on a zero exit; exit 2 is REFUSED.
func pdfjsTool(dir string) (tool, error) {
	node, err := exec.LookPath("node")
	if err != nil {
		return tool{}, fmt.Errorf("pdf.js is a JavaScript library and needs node: %w", err)
	}
	pkg, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return tool{}, fmt.Errorf("pdfjs-dist missing at %s (cd replication && npm install): %w",
			dir, err)
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return tool{}, fmt.Errorf("pdfjs-dist at %s: %w", dir, err)
	}
	mjs := filepath.Join(dir, "legacy", "build", "pdf.mjs")
	_, err = os.Stat(mjs)
	if err != nil {
		return tool{}, fmt.Errorf("pdfjs-dist at %s has no legacy/build/pdf.mjs: %w", dir, err)
	}
	nodeVersion, err := firstLine(node, "--version")
	if err != nil {
		return tool{}, fmt.Errorf("version query failed: %w", err)
	}
	v := "pdfjs-dist " + pkgVersion(pkg) + " (node " + nodeVersion + ")"
	return tool{name: "pdf.js", bin: node, version: v, lib: dir,
		args: func(file string) []string {
			return []string{"--input-type=module", "-e", pdfjsScript, "file://" + mjs, file}
		},
		classify: func(exit int, stdout, _ []byte) string {
			switch exit {
			case 0:
				return lastInt(stdout)
			case 2:
				return refused
			}
			return failed
		}}, nil
}

// pdfiumScript opens argv[1] with pypdfium2 and prints its page count. PdfiumError on open (bad
// format, password, …) is pdfium declining: exit 2, REFUSED. Any other exception exits 1: ERROR.
const pdfiumScript = `
import sys
import pypdfium2 as pdfium
try:
    doc = pdfium.PdfDocument(sys.argv[1])
except pdfium.PdfiumError as e:
    print(e, file=sys.stderr)
    sys.exit(2)
print(len(doc))
`

// pdfiumVersionScript prints the pypdfium2 version and the pdfium build it bundles.
const pdfiumVersionScript = `
import pypdfium2.version as v
print("pypdfium2", v.PYPDFIUM_INFO, "(pdfium", str(v.PDFIUM_INFO) + ")")
`

// pdfiumTool returns pdfium run through pypdfium2 (pip install pypdfium2), or why it cannot run.
// pdfium is the Chrome PDF viewer, so its count is the nearest available measure of "pages a human
// sees". pdfium has no CLI of its own: `python3 -I -c SCRIPT FILE`, with SCRIPT as pdfiumScript.
// Count: the integer on stdout on a zero exit; exit 2 is REFUSED.
func pdfiumTool() (tool, error) {
	py, err := exec.LookPath("python3")
	if err != nil {
		return tool{}, fmt.Errorf("pdfium is a C library and needs python3 for pypdfium2: %w", err)
	}
	v, err := firstLine(py, "-I", "-c", pdfiumVersionScript)
	if err != nil {
		return tool{}, fmt.Errorf("pypdfium2 import failed (pip install pypdfium2): %w", err)
	}
	return tool{name: "pdfium", bin: py, version: v,
		args: func(file string) []string { return []string{"-I", "-c", pdfiumScript, file} },
		classify: func(exit int, stdout, _ []byte) string {
			switch exit {
			case 0:
				return lastInt(stdout)
			case 2:
				return refused
			}
			return failed
		}}, nil
}

// pagecountArgs and pagecountClassify: `pagecount FILE`. Count: N from "FILE: N pages" on a zero
// exit. Exit 2 is a refusal (`refused: …` on stderr); anything else is ERROR.
func pagecountArgs(file string) []string { return []string{file} }

func pagecountClassify(exit int, stdout, _ []byte) string {
	switch exit {
	case 0:
		line := strings.TrimSuffix(strings.TrimSpace(string(stdout)), " pages")
		if i := strings.LastIndex(line, ": "); i >= 0 {
			return intOrError(line[i+2:])
		}
		return failed
	case 2:
		return refused
	}
	return failed
}

// countAfter returns the integer after prefix on the first line that starts with it (after
// leading spaces), or ERROR.
func countAfter(out []byte, prefix string) string {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), prefix); ok {
			return intOrError(v)
		}
	}
	return failed
}

// lastInt returns the last non-empty line of out as an integer, or ERROR.
func lastInt(out []byte) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return intOrError(lines[len(lines)-1])
}

func intOrError(s string) string {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return failed
	}
	return strconv.Itoa(n)
}

// firstLine runs bin with args and returns the first non-empty line of its combined output.
// Version flags print to stdout or stderr depending on the tool.
func firstLine(bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", bin, strings.Join(args, " "), err)
	}
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l, nil
		}
	}
	return "", fmt.Errorf("%s %s: no output", bin, strings.Join(args, " "))
}

// pkgVersion returns package.json's "version", or "unknown".
func pkgVersion(b []byte) string {
	var p struct{ Version string }
	if json.Unmarshal(b, &p) != nil || p.Version == "" {
		return "unknown"
	}
	return p.Version
}

// psString escapes s for a PostScript string literal.
func psString(s string) string {
	return strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(s)
}

// writeVersions writes one "NAME\tVERSION" line per tool to path.
func writeVersions(path string, tools []tool) error {
	var b strings.Builder
	for _, t := range tools {
		fmt.Fprintf(&b, "%s\t%s\n", t.name, clean(t.version))
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write versions: %w", err)
	}
	return nil
}

// clean keeps one row per line: tabs and newlines become spaces.
func clean(s string) string { return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s) }
