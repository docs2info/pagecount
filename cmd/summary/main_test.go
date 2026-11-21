package main

import (
	"strings"
	"testing"

	"github.com/docs2info/pagecount/internal/compare"
)

const tsv = `file	sha256	tool	version	result
a.pdf	x	pagecount	v	3
a.pdf	x	pdfinfo	v	3
a.pdf	x	gs	v	4
b.pdf	x	pagecount	v	REFUSED
b.pdf	x	pdfinfo	v	2
b.pdf	x	gs	v	2
c.pdf	x	pagecount	v	REFUSED
c.pdf	x	pdfinfo	v	2
c.pdf	x	gs	v	5
d.pdf	x	pagecount	v	REFUSED
d.pdf	x	pdfinfo	v	REFUSED
d.pdf	x	gs	v	ERROR
`

func summary(t *testing.T, decisions string) (string, error) {
	t.Helper()
	tb, err := compare.ReadTable(strings.NewReader(tsv))
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]compare.Decision
	if decisions != "" {
		if d, err = compare.ReadDecisions(strings.NewReader(decisions)); err != nil {
			t.Fatal(err)
		}
	}
	var b strings.Builder
	err = summarize(&b, tb, d)
	return b.String(), err
}

func TestSummarize(t *testing.T) {
	got, err := summary(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"files\t4\n",
		"pagecount  1      -      -         3        0\n",
		"pdfinfo    3      1      0         1        0\n",
		"gs         3      0      1         0        1\n",
		"different counts: 2\na.pdf\tpagecount=3\tpdfinfo=3\tgs=4\nc.pdf\t",
		"refusals: 3 of 4 files (75.0%)\n",
		"b.pdf\tpagecount=REFUSED\tpdfinfo=2\tgs=2\tcandidate wrong refusal\n",
		"c.pdf\tpagecount=REFUSED\tpdfinfo=2\tgs=5\n",
		"d.pdf\tpagecount=REFUSED\tpdfinfo=REFUSED\tgs=ERROR\n",
		"candidate wrong refusals: 1 of 3\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "decided") {
		t.Errorf("no decisions given, but reported:\n%s", got)
	}
}

func TestDecisions(t *testing.T) {
	got, err := summary(t, "file\tdecision\treason\nb.pdf\tcount 2\tboth agree\nc.pdf\trefuse\tx\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "decided: 1 right, 1 wrong, 1 undecided\n") ||
		!strings.Contains(got, "undecided\td.pdf\n") || strings.Contains(got, "wrong-refusal rate") {
		t.Errorf("partial decisions:\n%s", got)
	}
	got, err = summary(t, "file\tdecision\treason\na.pdf\tcount 4\tx\nb.pdf\tcount 2\tx\n"+
		"c.pdf\trefuse\tx\nd.pdf\trefuse\tx\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"wrong-refusal rate: 1 of 3 (33.3%)\n",
		"4. pagecount against decisions: 4 decided, 2 differ\n",
		"a.pdf\tpagecount=3\tpdfinfo=3\tgs=4\tdecision=count 4\n",
		"b.pdf\tpagecount=REFUSED\tpdfinfo=2\tgs=2\tdecision=count 2\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("all decided: missing %q in\n%s", want, got)
		}
	}
	if _, err := summary(t, "file\tdecision\treason\nz.pdf\trefuse\tx\n"); err == nil {
		t.Error("decision on a file not in the TSV: no error")
	}
}

func TestPolicyVoteSection(t *testing.T) {
	got, err := summary(t, "file\tdecision\treason\nb.pdf\tcount 2\tx\nc.pdf\trefuse\tx\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"a.pdf  REFUSED  3:1 4:1  none\n",
		"0 files differ from refusals.tsv, 1 undecided files with disagreement\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("partial decisions: missing %q in\n%s", want, got)
		}
	}
	got, err = summary(t, "file\tdecision\treason\na.pdf\tcount 3\tx\nb.pdf\trefuse\tx\n"+
		"c.pdf\trefuse\tx\nd.pdf\tcount 1\tx\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"a.pdf  REFUSED  3:1 4:1    count 3\n",
		"b.pdf  2        2:2        refuse\n",
		"d.pdf  REFUSED  REFUSED:1  count 1\n", // ERROR is not a vote
		"3 files differ from refusals.tsv, 0 undecided files with disagreement\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("all decided: missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "c.pdf  ") {
		t.Errorf("c.pdf tie → REFUSED matches its decision, but listed:\n%s", got)
	}
}
