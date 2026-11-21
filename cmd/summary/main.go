// summary answers: is pagecount's page count right?
//
// There is no human-checked count for any file, so "right" is measured by agreement. cmd/compare
// runs pagecount and seven other PDF tools (pdfinfo, mutool, qpdf, pdfcpu, gs, pdf.js, pdfium) on
// the same files: 200 court filings from RECAP and 45 damaged files written by the author. Every
// result is written to one table, replication/compare.tsv, one row per file and tool:
//
//	file  sha256  tool  version  result
//
// result is a page count ("3"), REFUSED (the tool declined with a documented error) or ERROR (it
// crashed, timed out or printed no count). summary reads that table and reports:
//
//  1. Per tool: how often it agreed and disagreed with pagecount, refused, or errored.
//  2. Files where two tools give different counts.
//  3. pagecount's refusals, with the other tools' results.
//
// On a damaged file the tools disagree, and pagecount's policy is to return what most of them
// return, or refuse on a tie. The author decided the intended result for each damaged file by
// hand in replication/refusals.tsv (file, decision "count N" or "refuse", reason). With
// -refusals, section 3 also gives the wrong-refusal rate (refusals decided "count N", over all
// refusals, once every refusal is decided), and summary also reports:
//
//  4. Each decided file where pagecount's result differs from its decision.
//  5. Each file where the policy vote (compare.Vote) differs from the decision, and each
//     undecided file where the tools disagree.
//
// Usage:
//
//	go run ./cmd/summary -refusals replication/refusals.tsv replication/compare.tsv
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/docs2info/pagecount/internal/compare"
)

const (
	refused = compare.Refused
	failed  = compare.Failed
)

// self is the tool whose results the others are compared with.
var self = compare.ToolNames[0]

func main() {
	var refusalsPath string
	flag.StringVar(&refusalsPath, "refusals", "", "hand-decided refusals TSV (file, decision, reason)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: summary [-refusals refusals.tsv] compare.tsv")
		os.Exit(2)
	}
	if err := run(os.Stdout, flag.Arg(0), refusalsPath); err != nil {
		fmt.Fprintln(os.Stderr, "summary:", err)
		os.Exit(1)
	}
}

func run(w io.Writer, tsvPath, refusalsPath string) error {
	f, err := os.Open(tsvPath)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer f.Close()
	t, err := compare.ReadTable(f)
	if err != nil {
		return fmt.Errorf("%s: %w", tsvPath, err)
	}
	var decisions map[string]compare.Decision
	if refusalsPath != "" {
		rf, err := os.Open(refusalsPath)
		if err != nil {
			return fmt.Errorf("open: %w", err)
		}
		defer rf.Close()
		if decisions, err = compare.ReadDecisions(rf); err != nil {
			return fmt.Errorf("%s: %w", refusalsPath, err)
		}
	}
	return summarize(w, t, decisions)
}

// line returns file and its result for every tool in t, as tab-separated "tool=result" fields;
// "-" marks a tool with no row for file.
func line(t *compare.Table, file string) string {
	parts := []string{file}
	for _, tool := range t.Tools {
		r, ok := t.Results[file][tool]
		if !ok {
			r = "-"
		}
		parts = append(parts, tool+"="+r)
	}
	return strings.Join(parts, "\t")
}

// disagrees reports whether two tools in t returned different counts for file.
func disagrees(t *compare.Table, file string) bool {
	first := ""
	for _, r := range t.Results[file] {
		if !compare.IsCount(r) {
			continue
		}
		if first == "" {
			first = r
		} else if r != first {
			return true
		}
	}
	return false
}

// candidate reports whether every other tool that returned a count for file returned the same
// one, and at least one did.
func candidate(t *compare.Table, file string) bool {
	count := ""
	for tool, r := range t.Results[file] {
		if tool == self || !compare.IsCount(r) {
			continue
		}
		if count != "" && r != count {
			return false
		}
		count = r
	}
	return count != ""
}

func summarize(w io.Writer, t *compare.Table, decisions map[string]compare.Decision) error {
	n := len(t.Files)
	fmt.Fprintf(w, "files\t%d\ntools\t%s\n\n", n, strings.Join(t.Tools, " "))

	fmt.Fprintln(w, "1. Per tool, against pagecount (agree/disagree: files where both returned a count)")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "tool\tcount\tagree\tdisagree\tREFUSED\tERROR")
	for _, tool := range t.Tools {
		var count, agree, disagree, ref, errs int
		for _, file := range t.Files {
			r, pc := t.Results[file][tool], t.Results[file][self]
			switch {
			case r == refused:
				ref++
			case compare.IsCount(r):
				count++
				if tool != self && compare.IsCount(pc) {
					if r == pc {
						agree++
					} else {
						disagree++
					}
				}
			default: // ERROR or no row
				errs++
			}
		}
		if tool == self {
			fmt.Fprintf(tw, "%s\t%d\t-\t-\t%d\t%d\n", tool, count, ref, errs)
		} else {
			fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\n", tool, count, agree, disagree, ref, errs)
		}
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("write: %w", err)
	}

	var dis []string
	for _, file := range t.Files {
		if disagrees(t, file) {
			dis = append(dis, file)
		}
	}
	fmt.Fprintf(w, "\n2. Files where two tools return different counts: %d\n", len(dis))
	for _, file := range dis {
		fmt.Fprintln(w, line(t, file))
	}

	var refusals []string
	for _, file := range t.Files {
		if t.Results[file][self] == refused {
			refusals = append(refusals, file)
		}
	}
	fmt.Fprintf(w, "\n3. pagecount refusals: %d of %d files (%s)\n", len(refusals), n, pct(len(refusals), n))
	candidates := 0
	for _, file := range refusals {
		mark := ""
		if candidate(t, file) {
			mark = "\tcandidate wrong refusal"
			candidates++
		}
		fmt.Fprintln(w, line(t, file)+mark)
	}
	fmt.Fprintf(w, "candidate wrong refusals: %d of %d\n", candidates, len(refusals))
	if decisions == nil {
		return nil
	}
	for file := range decisions {
		if _, ok := t.Results[file]; !ok {
			return fmt.Errorf("refusals: %s is not in this TSV", file)
		}
	}
	var right, wrong int
	var undecided []string
	for _, file := range refusals {
		d, ok := decisions[file]
		switch {
		case !ok:
			undecided = append(undecided, file)
		case d.Count < 0:
			right++
		default:
			wrong++
		}
	}
	fmt.Fprintf(w, "decided: %d right, %d wrong, %d undecided\n", right, wrong, len(undecided))
	if len(undecided) == 0 {
		fmt.Fprintf(w, "wrong-refusal rate: %d of %d (%s)\n", wrong, len(refusals), pct(wrong, len(refusals)))
	}
	for _, file := range undecided {
		fmt.Fprintln(w, "undecided\t"+file)
	}

	var differ []string
	for _, file := range t.Files {
		if d, ok := decisions[file]; ok && !d.Matches(t.Results[file][self]) {
			differ = append(differ, file)
		}
	}
	fmt.Fprintf(w, "\n4. pagecount against decisions: %d decided, %d differ\n",
		len(decisions), len(differ))
	for _, file := range differ {
		fmt.Fprintf(w, "%s\tdecision=%s\n", line(t, file), decisions[file])
	}

	fmt.Fprintln(w, "\n5. Policy vote (most common result of the other tools; tie → REFUSED)")
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "file\tpolicy\tvotes\tdecision")
	var against, open int
	for _, file := range t.Files {
		policy, votes, distinct := t.Vote(file)
		d, ok := decisions[file]
		switch {
		case ok && !d.Matches(policy):
			against++
		case !ok && distinct > 1:
			open++
		default:
			continue
		}
		dec := "none"
		if ok {
			dec = d.String()
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", file, policy, votes, dec)
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	fmt.Fprintf(w, "%d files differ from refusals.tsv, %d undecided files with disagreement\n",
		against, open)
	return nil
}

func pct(a, b int) string {
	if b == 0 {
		return "-"
	}
	return strconv.FormatFloat(100*float64(a)/float64(b), 'f', 1, 64) + "%"
}
