// Copyright © 2026 Peter Williams. All rights reserved.

package main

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
// Last, with or without -refusals, section 6 scores every tool against a vote, for all files and
// for each group of files sharing a first path element (recap/, damaged/, …). A result is right
// when it equals the vote. pagecount is scored against the vote of the other seven, beside two
// baselines that read nothing of the file: one that always refuses and one that always answers
// the group's most common voted count. Each other tool T is then paired with pagecount on a vote
// that leaves out both, so both are scored against the same answers; the files where only one of
// the two is right give McNemar's exact test, and "beats" is printed only when p < 0.05. Every
// rate has its count and 95% Wilson interval.
//
// With -arbiter, section 7 scores every tool against page counts made by an arbiter that saw no
// tool's output (a file of sha256, pages, method, note; pages "unknown" where it gave none). Each
// tool's arbiter score sits beside its score against the vote of the other tools on the same files,
// and each tool is paired with pagecount by McNemar's test. The scores are given twice: on the files
// the arbiter counted, and with the encrypted files whose note gives a count under the password
// "test123" added. The files where the arbiter's count differs from the vote, and the files it left
// unknown, are listed; the unknown ones are not scored.
//
// Usage:
//
//	go run ./cmd/summary -refusals replication/refusals.tsv replication/compare.tsv
//	go run ./cmd/summary -arbiter replication/arbiter-counts.tsv replication/test-compare.tsv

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
	var refusalsPath, arbiterPath string
	flag.StringVar(&refusalsPath, "refusals", "", "hand-decided refusals TSV (file, decision, reason)")
	flag.StringVar(&arbiterPath, "arbiter", "", "arbiter counts TSV (sha256, pages, method, note)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: summary [-refusals refusals.tsv] [-arbiter counts.tsv] compare.tsv")
		os.Exit(2)
	}
	if err := run(os.Stdout, flag.Arg(0), refusalsPath, arbiterPath); err != nil {
		fmt.Fprintln(os.Stderr, "summary:", err)
		os.Exit(1)
	}
}

func run(w io.Writer, tsvPath, refusalsPath, arbiterPath string) error {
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
	var arbiter map[string]compare.Count
	if arbiterPath != "" {
		af, err := os.Open(arbiterPath)
		if err != nil {
			return fmt.Errorf("open: %w", err)
		}
		defer af.Close()
		if arbiter, err = compare.ReadArbiter(af); err != nil {
			return fmt.Errorf("%s: %w", arbiterPath, err)
		}
	}
	if err := summarize(w, t, decisions); err != nil {
		return err
	}
	if arbiter == nil {
		return nil
	}
	return arbiterScores(w, t, arbiter)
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
		return scores(w, t)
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
	return scores(w, t)
}

func pct(a, b int) string {
	if b == 0 {
		return "-"
	}
	return strconv.FormatFloat(100*float64(a)/float64(b), 'f', 1, 64) + "%"
}

// group returns file's first path element, or "." for a file with no directory.
func group(file string) string {
	g, _, ok := strings.Cut(file, "/")
	if !ok {
		return "."
	}
	return g
}

// rate formats k right of n as "k/n p% [lo%, hi%]", the interval being the 95% Wilson interval.
func rate(k, n int) string {
	lo, hi := compare.Wilson(k, n)
	return fmt.Sprintf("%d/%d %s [%.1f%%, %.1f%%]", k, n, pct(k, n), 100*lo, 100*hi)
}

// scores writes section 6 for t: per group of files, then for all files, pagecount's score against
// the vote of the other tools, the always-refuse and most-common-count baselines, and one paired
// comparison of pagecount with each other tool on the vote that leaves out both.
func scores(w io.Writer, t *compare.Table) error {
	fmt.Fprintln(w, "\n6. Scores against the vote (right: equal to the vote; k/n rate [95% Wilson interval])")
	var groups []string
	byGroup := map[string][]string{}
	for _, file := range t.Files {
		g := group(file)
		if byGroup[g] == nil {
			groups = append(groups, g)
		}
		byGroup[g] = append(byGroup[g], file)
	}
	if len(groups) > 1 {
		groups = append(groups, "all")
		byGroup["all"] = t.Files
	}
	for _, g := range groups {
		files := byGroup[g]
		n := len(files)
		fmt.Fprintf(w, "group %s: %d files\n", g, n)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		right, refuse := 0, 0
		tally := map[int]int{}
		for _, file := range files {
			v, _, _ := t.Vote(file)
			if t.Results[file][self] == v {
				right++
			}
			if v == refused {
				refuse++
			} else if c, err := strconv.Atoi(v); err == nil {
				tally[c]++
			}
		}
		mode, modeN := -1, 0
		for c, k := range tally {
			if k > modeN || k == modeN && c < mode {
				mode, modeN = c, k
			}
		}
		fmt.Fprintf(tw, "  %s vs vote of the other %d\t%s\n", self, len(t.Tools)-1, rate(right, n))
		fmt.Fprintf(tw, "  baseline: always refuse\t%s\n", rate(refuse, n))
		if mode >= 0 {
			fmt.Fprintf(tw, "  baseline: always %d (most common vote)\t%s\n", mode, rate(modeN, n))
		} else {
			fmt.Fprintln(tw, "  baseline: most common vote\tnone (no file has a voted count)")
		}
		if err := tw.Flush(); err != nil {
			return fmt.Errorf("write: %w", err)
		}
		tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintf(tw, "  paired, vote without both\t%s\ttool\tonly %s\tonly tool\tMcNemar p\tverdict\n",
			self, self)
		for _, tool := range t.Tools {
			if tool == self {
				continue
			}
			var pr, tr, onlyP, onlyT int
			for _, file := range files {
				v, _, _ := t.VoteWithout(file, self, tool)
				p, q := t.Results[file][self] == v, t.Results[file][tool] == v
				if p {
					pr++
				}
				if q {
					tr++
				}
				switch {
				case p && !q:
					onlyP++
				case q && !p:
					onlyT++
				}
			}
			pv := compare.McNemar(onlyP, onlyT)
			verdict := "within noise"
			switch {
			case pv < 0.05 && onlyP > onlyT:
				verdict = self + " beats " + tool
			case pv < 0.05 && onlyT > onlyP:
				verdict = tool + " beats " + self
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%d\t%d\t%.3g\t%s\n", tool, rate(pr, n), rate(tr, n),
				onlyP, onlyT, pv, verdict)
		}
		if err := tw.Flush(); err != nil {
			return fmt.Errorf("write: %w", err)
		}
	}
	return nil
}
