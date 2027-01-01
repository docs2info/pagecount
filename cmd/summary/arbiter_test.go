// Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

package main

// arbiter_test.go holds arbiterScores to its counts: tools scored on the arbiter's counted files,
// then with test123 counts added, files where the arbiter and the vote differ, the unknown files
// listed but not scored, and an error when the arbiter and the table name different files.

import (
	"strings"
	"testing"

	"github.com/docs2info/pagecount/internal/compare"
)

const arbiterTSV = `file	sha256	tool	version	result
a.pdf	sa	pagecount	v	3
a.pdf	sa	pdfinfo	v	3
a.pdf	sa	gs	v	4
b.pdf	sb	pagecount	v	REFUSED
b.pdf	sb	pdfinfo	v	2
b.pdf	sb	gs	v	2
c.pdf	sc	pagecount	v	REFUSED
c.pdf	sc	pdfinfo	v	1
c.pdf	sc	gs	v	REFUSED
d.pdf	sd	pagecount	v	REFUSED
d.pdf	sd	pdfinfo	v	REFUSED
d.pdf	sd	gs	v	REFUSED
`

const arbiterCounts = "sha256\tpages\tmethod\tnote\n" +
	"sa\t4\txref\t\n" +
	"sb\t2\txref\t\n" +
	"sc\tunknown\tnone\twith user password \"test123\" the xref walk gives 1\n" +
	"sd\tunknown\tnone\tno /Pages\n"

func arbiterRun(t *testing.T, counts string) (string, error) {
	t.Helper()
	tb, err := compare.ReadTable(strings.NewReader(arbiterTSV))
	if err != nil {
		t.Fatal(err)
	}
	a, err := compare.ReadArbiter(strings.NewReader(counts))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	err = arbiterScores(&b, tb, a)
	return b.String(), err
}

func TestArbiterScores(t *testing.T) {
	got, err := arbiterRun(t, arbiterCounts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"arbiter: 2 files\n",
		"pagecount  0/2 0.0%",
		"pdfinfo    1/2 50.0%",
		"gs         2/2 100.0%",
		"arbiter + test123 (encrypted files counted with that password): 3 files\n",
		"pdfinfo    2/3 66.7%",
		"arbiter and vote differ on counted files: 1\na.pdf\tpagecount=3\tpdfinfo=3\tgs=4\t" +
			"arbiter=4\tvote=REFUSED\t\n",
		"arbiter unknown, not scored: 2\nc.pdf\t",
		"\nd.pdf\tpagecount=REFUSED\tpdfinfo=REFUSED\tgs=REFUSED\tvote=REFUSED\tno /Pages\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestArbiterFilesMismatch(t *testing.T) {
	if _, err := arbiterRun(t, strings.Replace(arbiterCounts, "sd\t", "se\t", 1)); err == nil {
		t.Error("arbiter naming a file not in the table: no error")
	}
	if _, err := arbiterRun(t, strings.TrimSuffix(arbiterCounts, "sd\tunknown\tnone\tno /Pages\n")); err == nil {
		t.Error("arbiter missing a file: no error")
	}
}
