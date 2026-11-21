# replication

This directory runs the comparison of pagecount with seven other PDF tools and holds its inputs
and outputs.

## What run.sh does

`run.sh` builds pagecount from `HEAD`, runs the eight tools (pagecount, pdfinfo, mutool, qpdf,
pdfcpu, gs, pdf.js, pdfium) on every file in `files.csv`, and writes `compare.tsv`, `summary.txt`
and `versions.txt` here. It copies `compare.tsv` and `summary.txt` to `history/compare-DATE.tsv`
and `history/summary-DATE.txt`. Before the run it checks every file against its SHA-256 in
`files.csv`. If any tool cannot run, the run fails and names it.

## Inputs

- `files.csv`: the 245 files, one row each. Header `path,sha256,source,url`. `recap/` paths are
  the 200 RECAP court filings, `url` their CourtListener source; `damaged/` paths are the 45
  damaged files written by the author (`internal/pdf/damaged_cases_test.go`).
- `recap-selection.md`: how the 200 RECAP files were chosen. CourtListener's public search API,
  documents whose docket-entry description contains "redacted", newest first, from five named
  districts. Exclusions: documents with no PDF available, documents with no page count or over 60
  pages, and downloads that failed or were not a PDF; how many were skipped was not recorded.
- `tools.txt`: the eight tool names, one per line, no header.
- `refusals.tsv`: the author's decision for each damaged file whose result a damage rule decides.
  Header `file	decision	reason`; decision is `count N` or `refuse`.

## Outputs

- `compare.tsv`: one row per file and tool. Header `file	sha256	tool	version	result`. result is
  a page count, `REFUSED` (the tool declined with a documented error) or `ERROR` (it crashed,
  timed out or printed no count).
- `summary.txt`: `cmd/summary` run on `compare.tsv` with `-refusals refusals.tsv`. Its
  `run` line gives the run date. Five sections:
  1. per tool: count, agree and disagree with pagecount, refused, error;
  2. files where two tools give different counts;
  3. pagecount's refusals, with the other tools' results and the wrong-refusal rate;
  4. decided files where pagecount's result differs from `refusals.tsv`;
  5. files where the policy vote (`compare.Vote`) differs from `refusals.tsv`, or where there is
     no decision and the tools disagree.
- `versions.txt`: `tool	version` for each tool run.

## How to run it

With the 200 RECAP files in `DIR`, every tool installed, and pdf.js installed by `npm install` in
this directory:

```sh
RECAP_DIR=DIR replication/run.sh
```

## The test that reads it

`replication_test.go`, `TestPolicyVote`: for every `damaged/` file in `compare.tsv`, pagecount's
result equals the policy vote (`compare.Vote`) of the other seven tools; where `refusals.tsv`
decides the file, its decision and reason match that vote; where the tools disagree, the file has
a decision.
