// Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

package main

// arbiter.go scores every tool against counts made by an arbiter that saw no tool's output, beside
// each tool's score against the vote on the same files, so the two kinds of ground truth can be
// compared.

import (
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"

	"github.com/docs2info/pagecount/internal/compare"
)

// arbiterScores writes section 7 for t against the arbiter counts a, keyed by SHA-256. It scores
// every tool on the files a counts, then again with the test123 counts added; pairs each tool with
// pagecount by McNemar's exact test; lists the files where a's count differs from the vote of the
// tools other than pagecount; and lists, unscored, the files a left unknown. It returns an error
// when t and a do not name the same files.
func arbiterScores(w io.Writer, t *compare.Table, a map[string]compare.Count) error {
	if len(a) != len(t.Files) {
		return fmt.Errorf("arbiter: %d files, compare table %d", len(a), len(t.Files))
	}
	for _, file := range t.Files {
		if _, ok := a[t.SHA256[file]]; !ok {
			return fmt.Errorf("arbiter: no row for %s", file)
		}
	}
	fmt.Fprintln(w, "\n7. Scores against the arbiter (right: equal to the arbiter's count; "+
		"k/n rate [95% Wilson interval])")
	counted := func(file string) (string, bool) {
		k := a[t.SHA256[file]]
		return strconv.Itoa(k.Pages), k.Pages >= 0
	}
	withTest123 := func(file string) (string, bool) {
		k := a[t.SHA256[file]]
		if k.Pages < 0 && k.Test123 >= 0 {
			return strconv.Itoa(k.Test123), true
		}
		return counted(file)
	}
	if err := arbiterGroup(w, t, "arbiter", counted); err != nil {
		return err
	}
	if err := arbiterGroup(w, t, "arbiter + test123 (encrypted files counted with that password)",
		withTest123); err != nil {
		return err
	}

	var differ, unknown []string
	for _, file := range t.Files {
		v, _, _ := t.Vote(file)
		if c, ok := counted(file); !ok {
			unknown = append(unknown, file)
		} else if c != v {
			differ = append(differ, file)
		}
	}
	fmt.Fprintf(w, "arbiter and vote differ on counted files: %d\n", len(differ))
	for _, file := range differ {
		v, _, _ := t.Vote(file)
		k := a[t.SHA256[file]]
		fmt.Fprintf(w, "%s\tarbiter=%d\tvote=%s\t%s\n", line(t, file), k.Pages, v, k.Note)
	}
	fmt.Fprintf(w, "arbiter unknown, not scored: %d\n", len(unknown))
	for _, file := range unknown {
		v, _, _ := t.Vote(file)
		fmt.Fprintf(w, "%s\tvote=%s\t%s\n", line(t, file), v, a[t.SHA256[file]].Note)
	}
	return nil
}

// arbiterGroup writes, under label, the scores of every tool in t on the files truth gives an
// answer for: against truth, and against the vote of the other tools on the same files; then
// each tool paired with pagecount against truth.
func arbiterGroup(w io.Writer, t *compare.Table, label string,
	truth func(file string) (string, bool)) error {
	var files []string
	for _, file := range t.Files {
		if _, ok := truth(file); ok {
			files = append(files, file)
		}
	}
	n := len(files)
	right := func(tool, file string) bool {
		c, _ := truth(file)
		return t.Results[file][tool] == c
	}
	fmt.Fprintf(w, "%s: %d files\n", label, n)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  tool\tarbiter\tvote of the other %d\tonly %s\tonly tool\tMcNemar p\tverdict\n",
		len(t.Tools)-1, self)
	for _, tool := range t.Tools {
		var ar, vr, onlyP, onlyT int
		for _, file := range files {
			q := right(tool, file)
			if q {
				ar++
			}
			if v, _, _ := t.VoteWithout(file, tool); t.Results[file][tool] == v {
				vr++
			}
			switch p := right(self, file); {
			case p && !q:
				onlyP++
			case q && !p:
				onlyT++
			}
		}
		if tool == self {
			fmt.Fprintf(tw, "  %s\t%s\t%s\t-\t-\t-\t-\n", tool, rate(ar, n), rate(vr, n))
			continue
		}
		pv := compare.McNemar(onlyP, onlyT)
		verdict := "within noise"
		switch {
		case pv < 0.05 && onlyP > onlyT:
			verdict = self + " beats " + tool
		case pv < 0.05 && onlyT > onlyP:
			verdict = tool + " beats " + self
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\t%d\t%d\t%.3g\t%s\n", tool, rate(ar, n), rate(vr, n),
			onlyP, onlyT, pv, verdict)
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}
