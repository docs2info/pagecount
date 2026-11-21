package replication

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/docs2info/pagecount/internal/compare"
)

// TestToolsTxt checks tools.txt holds compare.ToolNames, one per line, in order, and nothing else:
// the comparison set in code and the one the replication check reads must stay the same.
func TestToolsTxt(t *testing.T) {
	b, err := os.ReadFile("tools.txt")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if !slices.Equal(got, compare.ToolNames) {
		t.Errorf("tools.txt %q, compare.ToolNames %q", got, compare.ToolNames)
	}
}

// TestReplicationComplete checks compare.tsv and versions.txt hold a complete run of every tool in
// compare.ToolNames.
func TestReplicationComplete(t *testing.T) {
	tsv, err := os.ReadFile("compare.tsv")
	if err != nil {
		t.Fatal(err)
	}
	versions, err := os.ReadFile("versions.txt")
	if err != nil {
		t.Fatal(err)
	}
	fails, err := replicationFailures(compare.ToolNames, string(tsv), string(versions))
	if err != nil {
		t.Fatalf("compare.tsv: %v", err)
	}
	for _, f := range fails {
		t.Errorf("compare.tsv: %s", f)
	}
}

// TestPolicyVote checks, for every damaged/ file in compare.tsv, that pagecount's result is the
// policy vote of the other tools, and that refusals.tsv records that vote and its reason wherever
// it decides the file or the tools disagree.
func TestPolicyVote(t *testing.T) {
	f, err := os.Open("compare.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tb, err := compare.ReadTable(f)
	if err != nil {
		t.Fatalf("compare.tsv: %v", err)
	}
	rf, err := os.Open("refusals.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer rf.Close()
	decisions, err := compare.ReadDecisions(rf)
	if err != nil {
		t.Fatalf("refusals.tsv: %v", err)
	}

	self := compare.ToolNames[0]
	damaged := 0
	for _, file := range tb.Files {
		if !strings.HasPrefix(file, "damaged/") {
			continue
		}
		damaged++
		policy, votes, distinct := tb.Vote(file)
		pc := tb.Results[file][self]
		d, decided := decisions[file]
		if pc != policy {
			t.Errorf("%s: pagecount %s, policy %s (votes %s)", file, pc, policy, votes)
		}
		if decided && !d.Matches(policy) {
			t.Errorf("%s: refusals.tsv %s, policy %s (votes %s)", file, d, policy, votes)
		}
		if want := compare.VoteReason(policy, votes); decided && d.Reason != want {
			t.Errorf("%s: refusals.tsv reason %q, vote says %q (votes %s)", file, d.Reason, want,
				votes)
		}
		if !decided && distinct > 1 {
			t.Errorf("%s: tools disagree, no decision in refusals.tsv (votes %s)", file, votes)
		}
	}
	if damaged == 0 {
		t.Fatal("compare.tsv: no damaged/ files")
	}
}

// replicationFailures returns one "TOOL: reason" string per gap for each name in tools: a distinct
// value of tsv's file column with no row, or more than one row, for that tool; no versions line
// "NAME\tVERSION" for it; or a version saying "not run". tsv is tab-separated with a header naming
// file and tool columns. It returns an error if the header lacks either column or a row is short.
func replicationFailures(tools []string, tsv, versions string) ([]string, error) {
	lines := strings.Split(strings.TrimRight(tsv, "\n"), "\n")
	fc, tc := -1, -1
	for i, h := range strings.Split(lines[0], "\t") {
		switch strings.TrimSpace(h) {
		case "file":
			fc = i
		case "tool":
			tc = i
		}
	}
	if fc < 0 || tc < 0 {
		return nil, fmt.Errorf("header %q has no file and tool columns", lines[0])
	}
	type key struct{ tool, file string }
	rows := map[key]int{}
	var files []string
	seen := map[string]bool{}
	for n, l := range lines[1:] {
		c := strings.Split(l, "\t")
		if len(c) <= max(fc, tc) {
			return nil, fmt.Errorf("row %d: %d columns: %q", n+2, len(c), l)
		}
		f := strings.TrimSpace(c[fc])
		if !seen[f] {
			seen[f] = true
			files = append(files, f)
		}
		rows[key{strings.TrimSpace(c[tc]), f}]++
	}
	ver := map[string]string{}
	for _, l := range strings.Split(versions, "\n") {
		if name, v, ok := strings.Cut(strings.TrimRight(l, "\r"), "\t"); ok {
			ver[name] = strings.TrimSpace(v)
		}
	}
	var fails []string
	for _, name := range tools {
		missing, first := 0, ""
		for _, f := range files {
			switch c := rows[key{name, f}]; {
			case c == 0:
				if missing++; missing == 1 {
					first = f
				}
			case c > 1:
				fails = append(fails, fmt.Sprintf("%s: %d rows for %s, want 1", name, c, f))
			}
		}
		switch {
		case len(files) == 0:
			fails = append(fails, name+": no rows (comparison file has none)")
		case missing == len(files):
			fails = append(fails, fmt.Sprintf("%s: no rows (0 of %d files)", name, len(files)))
		case missing > 0:
			fails = append(fails, fmt.Sprintf("%s: no row for %d of %d files (e.g. %s)",
				name, missing, len(files), first))
		}
		v, ok := ver[name]
		switch {
		case !ok:
			fails = append(fails, name+": no NAME<TAB>VERSION line in versions.txt")
		case v == "":
			fails = append(fails, name+": empty version in versions.txt")
		case strings.Contains(strings.ToLower(v), "not run"):
			fails = append(fails, fmt.Sprintf("%s: versions.txt says %q", name, v))
		}
	}
	return fails, nil
}

// TestReplicationFailures checks replicationFailures passes complete input and names each gap.
func TestReplicationFailures(t *testing.T) {
	tsv := "file\tsha256\ttool\tversion\tresult\n" +
		"a.pdf\tx\tp\t1\t3\nb.pdf\tx\tp\t1\t2\n" +
		"a.pdf\tx\tq\t1\t3\na.pdf\tx\tq\t1\t3\n"
	fails, err := replicationFailures([]string{"p"}, tsv, "p\t1\n")
	if err != nil || len(fails) != 0 {
		t.Errorf("complete tool p: %v, %v", fails, err)
	}
	fails, err = replicationFailures([]string{"q", "r"}, tsv, "q\t1\nr\tnot run: not installed\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"q: 2 rows for a.pdf, want 1",
		"q: no row for 1 of 2 files (e.g. b.pdf)",
		"r: no rows (0 of 2 files)",
		`r: versions.txt says "not run: not installed"`,
	}
	if !slices.Equal(fails, want) {
		t.Errorf("got %q\nwant %q", fails, want)
	}
	if _, err := replicationFailures([]string{"p"}, "a\tb\n", ""); err == nil {
		t.Error("header without file and tool columns: no error")
	}
}
