// Copyright © 2026 Peter Williams. All rights reserved.

package compare

// Package compare reads the page count each of eight tools reports for each PDF in a set and works
// out which count the tools, taken together, say is right.
//
// Table holds one result per (file, tool). A result is a page count ("3"), Refused (the tool
// declined with a documented error) or Failed (the tool crashed, timed out or printed no count).
// Write writes a Table as tab-separated text; ReadTable reads it back.
//
// Vote is the judgement for one file: the most common result among the seven tools other than
// pagecount, Failed not counted; a tie is Refused. VoteReason names how the vote went:
// "majority counts", "majority refuses" or "tie".
//
// Decision is what pagecount is meant to return for one file, "count N" or "refuse", with the
// reason. ReadDecisions fills a map from tab-separated text with the header file, decision, reason.
// A Decision is correct when it equals the Vote for that file.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ReadTable reads a Table written by Write from r. It returns an error for a missing header, a row
// without five columns, a result that is not a count, Refused or Failed, a second row for one
// (file, tool), or no pagecount rows.
func ReadTable(r io.Reader) (*Table, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	if !sc.Scan() || sc.Text() != header {
		return nil, errors.New("missing header file, sha256, tool, version, result")
	}
	t := Table{Results: map[string]map[string]string{}, SHA256: map[string]string{},
		Version: map[string]string{}}
	seenTool := map[string]bool{}
	for n := 2; sc.Scan(); n++ {
		c := strings.Split(sc.Text(), "\t")
		if len(c) != 5 {
			return nil, fmt.Errorf("line %d: %d columns, want 5", n, len(c))
		}
		file, sum, tool, version, result := c[0], c[1], c[2], c[3], c[4]
		if !IsCount(result) && result != Refused && result != Failed {
			return nil, fmt.Errorf("line %d: result %q is not a count, %s or %s",
				n, result, Refused, Failed)
		}
		if t.Results[file] == nil {
			t.Results[file] = map[string]string{}
			t.Files = append(t.Files, file)
			t.SHA256[file] = sum
		}
		if _, dup := t.Results[file][tool]; dup {
			return nil, fmt.Errorf("line %d: second row for %s, %s", n, file, tool)
		}
		t.Results[file][tool] = result
		if !seenTool[tool] {
			seenTool[tool] = true
			t.Tools = append(t.Tools, tool)
			t.Version[tool] = version
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	if !seenTool[self] {
		return nil, errors.New("no pagecount rows")
	}
	return &t, nil
}

// header is the first line of a Table on disk.
const header = "file\tsha256\ttool\tversion\tresult"

// Write writes t to w as tab-separated text: header, then one row per (file, tool) that has a
// result, files and tools in t's order. It returns an error, writing nothing, if a field holds a
// tab, CR or LF, and any error from w.
func (t *Table) Write(w io.Writer) error {
	var b strings.Builder
	b.WriteString(header + "\n")
	for _, file := range t.Files {
		for _, tool := range t.Tools {
			result, ok := t.Results[file][tool]
			if !ok {
				continue
			}
			row := [5]string{file, t.SHA256[file], tool, t.Version[tool], result}
			for _, f := range row {
				if strings.ContainsAny(f, "\t\r\n") {
					return fmt.Errorf("%s, %s: field %q holds a tab or line break", file, tool, f)
				}
			}
			b.WriteString(strings.Join(row[:], "\t") + "\n")
		}
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write table: %w", err)
	}
	return nil
}

// ToolNames lists the eight tools. pagecount is first; the other seven are the tools its results
// are compared with.
var ToolNames = []string{"pagecount", "pdfinfo", "mutool", "qpdf", "pdfcpu", "gs", "pdf.js", "pdfium"}

// Result values other than a count.
const (
	Refused = "REFUSED" // the tool declined with a defined signal
	Failed  = "ERROR"   // the tool crashed, timed out, or exited cleanly without a count
)

// self is the tool whose results the others are compared with.
var self = ToolNames[0]

// Table is the result of running every tool on every file: Results[file][tool] is a page count
// ("3"), Refused (the tool declined with a documented error) or Failed (it crashed, timed out or
// printed no count). Files and Tools are in first-seen order. On disk a Table is tab-separated
// text with the header file, sha256, tool, version, result and one row per (file, tool); Write
// writes it and ReadTable reads it back.
type Table struct {
	Files, Tools []string
	Results      map[string]map[string]string
	SHA256       map[string]string // hex SHA-256 of each file's bytes, by file
	Version      map[string]string // version of each tool, by tool
}

// Decision is what pagecount should return for one file: Count pages, or a refusal when Count is
// -1. Reason says why.
type Decision struct {
	Count  int
	Reason string
}

// String returns d as "count N", or "refuse" when d.Count is negative.
func (d Decision) String() string {
	if d.Count < 0 {
		return "refuse"
	}
	return "count " + strconv.Itoa(d.Count)
}

// Matches reports whether result (a count, Refused or Failed) is what d says pagecount should
// return.
func (d Decision) Matches(result string) bool {
	if d.Count < 0 {
		return result == Refused
	}
	return result == strconv.Itoa(d.Count)
}

// ReadDecisions parses tab-separated text from r, with the header file, decision, reason, into
// decisions by file. It returns an error for a missing header, a row without a reason, a decision
// that is not "count N" or "refuse", or a second decision for one file.
func ReadDecisions(r io.Reader) (map[string]Decision, error) {
	d := map[string]Decision{}
	sc := bufio.NewScanner(r)
	if !sc.Scan() || sc.Text() != "file\tdecision\treason" {
		return nil, errors.New("missing header file, decision, reason")
	}
	for n := 2; sc.Scan(); n++ {
		c := strings.SplitN(sc.Text(), "\t", 3)
		if len(c) != 3 || strings.TrimSpace(c[2]) == "" {
			return nil, fmt.Errorf("line %d: want file, decision, reason", n)
		}
		count := -1
		if c[1] != "refuse" {
			v, ok := strings.CutPrefix(c[1], "count ")
			if !ok || !IsCount(v) {
				return nil, fmt.Errorf("line %d: decision %q is not \"count N\" or \"refuse\"",
					n, c[1])
			}
			count, _ = strconv.Atoi(v)
		}
		if _, dup := d[c[0]]; dup {
			return nil, fmt.Errorf("line %d: second decision for %s", n, c[0])
		}
		d[c[0]] = Decision{count, c[2]}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	return d, nil
}

// IsCount returns true if `s` is a non-negative decimal integer.
func IsCount(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0
}

// Vote tallies the results of every tool but pagecount for file, ignoring Failed. It returns the
// most common result (Refused on a tie, or when there are no votes), the tally as "value:votes"
// fields ordered by votes descending, then counts ascending, then Refused, and the number of
// distinct values.
func (t *Table) Vote(file string) (policy, votes string, distinct int) {
	return t.VoteWithout(file, self)
}

// VoteWithout is Vote with every tool in exclude left out of the tally instead of pagecount
// alone.
func (t *Table) VoteWithout(file string, exclude ...string) (policy, votes string, distinct int) {
	tally := map[string]int{}
	for tool, r := range t.Results[file] {
		if r != Failed && !slices.Contains(exclude, tool) {
			tally[r]++
		}
	}
	values := make([]string, 0, len(tally))
	for v := range tally {
		values = append(values, v)
	}
	sort.Slice(values, func(i, j int) bool {
		a, b := values[i], values[j]
		if tally[a] != tally[b] {
			return tally[a] > tally[b]
		}
		if a == Refused || b == Refused {
			return b == Refused
		}
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		return x < y
	})
	policy = Refused
	if len(values) == 1 || len(values) > 1 && tally[values[0]] > tally[values[1]] {
		policy = values[0]
	}
	fields := make([]string, len(values))
	for i, v := range values {
		fields[i] = v + ":" + strconv.Itoa(tally[v])
	}
	return policy, strings.Join(fields, " "), len(values)
}

// VoteReason returns the reason for a vote with result policy and tally votes
// ("value:n" fields, most votes first): "tie" when the top two values have equal votes, otherwise
// "majority refuses" or "majority counts" by policy.
func VoteReason(policy, votes string) string {
	f := strings.Fields(votes)
	if len(f) > 1 {
		_, a, _ := strings.Cut(f[0], ":")
		_, b, _ := strings.Cut(f[1], ":")
		if a == b {
			return "tie"
		}
	}
	if policy == Refused {
		return "majority refuses"
	}
	return "majority counts"
}
