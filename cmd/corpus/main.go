// corpus compares pagecount's page count with poppler's pdfinfo on every PDF listed in
// replication/corpus.txt (one "<path> <sha256>" line per file, path relative to the repo root; run
// it from there). It fails, naming each file, if any listed file is missing or its SHA-256 differs.
// It writes one TSV row per file and prints a summary: agree, refused (grouped by error), disagree.
//
//	go run ./cmd/corpus [-o corpus.tsv]
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/docs2info/pagecount/internal/pdf"
)

// corpusList is the file list, relative to the repo root.
const corpusList = "replication/corpus.txt"

// entry is one listed file: path relative to the corpus root, and sum, its expected SHA-256 as 64
// lowercase hex digits.
type entry struct {
	path string
	sum  string
}

// row is one file's result. pagecountCount and pdfinfoCount are -1 when absent. CountPages
// warnings (damage it counted through) aren't recorded; the count is.
type row struct {
	file           string
	pagecountCount int
	pagecountErr   string
	pdfinfoCount   int
}

func main() {
	var out string
	var timeout time.Duration
	flag.StringVar(&out, "o", "corpus.tsv", "TSV output path")
	flag.DurationVar(&timeout, "timeout", time.Minute, "per-file pdfinfo timeout")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: corpus [-o corpus.tsv]")
		os.Exit(2)
	}
	pdfinfo, err := exec.LookPath("pdfinfo")
	if err != nil {
		fmt.Fprintln(os.Stderr, "corpus: pdfinfo not found on PATH (install poppler-utils):", err)
		os.Exit(1)
	}
	entries, err := readList(corpusList)
	if err != nil {
		fmt.Fprintln(os.Stderr, "corpus:", err)
		os.Exit(1)
	}
	rows, err := run(".", entries, pdfinfo, timeout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "corpus:", err)
		os.Exit(1)
	}
	if err := writeTSV(out, rows); err != nil {
		fmt.Fprintln(os.Stderr, "corpus:", err)
		os.Exit(1)
	}
	summarize(os.Stdout, rows)
}

// readList parses the file at path as non-empty lines of "<path> <sha256>", split at the last
// space, and returns one entry per line. It returns an error if the file cannot be read, lists no
// files, or has a line without a 64-digit lowercase hex SHA-256.
func readList(path string) ([]entry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("file list: %w", err)
	}
	var entries []entry
	for i, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		j := strings.LastIndexByte(line, ' ')
		if j <= 0 || !isSHA256(line[j+1:]) {
			return nil, fmt.Errorf("file list %s:%d: want \"<path> <sha256>\", got %q", path, i+1, line)
		}
		entries = append(entries, entry{path: line[:j], sum: line[j+1:]})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("file list %s: no files", path)
	}
	return entries, nil
}

// isSHA256 reports whether s is 64 lowercase hex digits.
func isSHA256(s string) bool {
	if len(s) != 2*sha256.Size {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// verify checks every entry's file under root exists and has its listed SHA-256. It returns nil, or
// one joined error naming each file that is missing, unreadable, or differs.
func verify(root string, entries []entry) error {
	var errs []error
	for _, e := range entries {
		sum, err := fileSHA256(filepath.Join(root, e.path))
		if err != nil {
			errs = append(errs, fmt.Errorf("corpus file %s: %w", e.path, err))
		} else if sum != e.sum {
			errs = append(errs, fmt.Errorf("corpus file %s: sha256 %s, want %s", e.path, sum, e.sum))
		}
	}
	return errors.Join(errs...)
}

// fileSHA256 returns the lowercase hex SHA-256 of the file at path.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// run verifies entries under root, then evaluates each file in order and returns one row per file.
// It fails before evaluating anything if any listed file is missing or its SHA-256 differs: a listed
// file is a named input, not optional.
func run(root string, entries []entry, pdfinfo string, timeout time.Duration) ([]row, error) {
	if err := verify(root, entries); err != nil {
		return nil, err
	}
	rows := make([]row, 0, len(entries))
	for i, e := range entries {
		rel := e.path
		path := filepath.Join(root, rel)
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("corpus file %s: %w", rel, err)
		}
		r := row{file: rel, pagecountCount: -1, pdfinfoCount: -1}
		if n, _, err := pdf.CountPages(b); err != nil {
			r.pagecountErr = err.Error()
		} else {
			r.pagecountCount = n
		}
		r.pdfinfoCount = pdfinfoPages(pdfinfo, path, timeout)
		fmt.Fprintf(os.Stderr, "%d\t%s\n", i+1, rel)
		rows = append(rows, r)
	}
	return rows, nil
}

// pdfinfoPages returns pdfinfo's "Pages:" value, or -1 if pdfinfo fails, times out, or prints
// none. Output is parsed even on a non-zero exit: pdfinfo often reports pages despite warnings.
func pdfinfoPages(pdfinfo, path string, timeout time.Duration) int {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, _ := exec.CommandContext(ctx, pdfinfo, path).Output()
	return parsePages(out)
}

func parsePages(out []byte) int {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "Pages:"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				return n
			}
		}
	}
	return -1
}

func (r row) refused() bool { return r.pagecountErr != "" }
func (r row) agree() bool   { return !r.refused() && r.pagecountCount == r.pdfinfoCount }

func (r row) tsv() string {
	return strings.Join([]string{clean(r.file), count(r.pagecountCount), clean(r.pagecountErr),
		count(r.pdfinfoCount)}, "\t")
}

func count(n int) string {
	if n < 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// clean keeps one row per line: tabs and newlines in paths or error text become spaces.
func clean(s string) string { return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s) }

func writeTSV(path string, rows []row) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	w := bufio.NewWriter(f)
	fmt.Fprintln(w, "file\tpagecount_count\tpagecount_error\tpdfinfo_count")
	for _, r := range rows {
		fmt.Fprintln(w, r.tsv())
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func summarize(w io.Writer, rows []row) {
	var agree int
	var disagree []row
	refused := map[string]int{}
	for _, r := range rows {
		switch {
		case r.refused():
			refused[r.pagecountErr]++
		case r.agree():
			agree++
		default:
			disagree = append(disagree, r)
		}
	}
	total := 0
	errs := make([]string, 0, len(refused))
	for e, n := range refused {
		errs = append(errs, e)
		total += n
	}
	// Most frequent first; ties alphabetical so output is stable.
	sort.Slice(errs, func(i, j int) bool {
		if refused[errs[i]] != refused[errs[j]] {
			return refused[errs[i]] > refused[errs[j]]
		}
		return errs[i] < errs[j]
	})
	fmt.Fprintf(w, "files\t%d\nagree\t%d\nrefused\t%d\n", len(rows), agree, total)
	for _, e := range errs {
		fmt.Fprintf(w, "  %d\t%s\n", refused[e], clean(e))
	}
	fmt.Fprintf(w, "disagree\t%d\n", len(disagree))
	if len(disagree) > 0 {
		fmt.Fprintln(w, "  file\tpagecount_count\tpagecount_error\tpdfinfo_count")
		for _, r := range disagree {
			fmt.Fprintln(w, "  "+r.tsv())
		}
	}
}
