# Plan for the held-out test of pagecount

Written 2026-11-21, after the results already in this directory. Those results came first: the
runs of 2026-11-07, -08 and -09 (`history/`, committed in `e6d668c7`) had no plan, so their question,
metric and sample were not fixed before they were seen, and this plan cannot be backdated to them.
They are reported as **validation**: every one of their 245 files was used to build or debug
pagecount. This plan covers the first run on the test set below, which no run has yet touched.

## Question

How many pages does this PDF have? The answer is the page count a reader sees in a viewer
(README, "Question").

## Ground truth

No person makes ground truth for the test set. For each file it is the vote of the seven tools
other than pagecount (pdfinfo, mutool, qpdf, pdfcpu, gs, pdf.js, pdfium): their most common
result, ERROR not counted, a tie being REFUSED (`compare.Vote`, `internal/compare/compare.go`).
That rule is committed before the run, so nobody sees pagecount's output on these files before
the truth is fixed. It measures agreement, not accuracy: the tools can all be wrong together.

## Metric

A result is right when it equals the vote. For pagecount: right files out of 400, with the count
and 95% Wilson interval (`go run ./cmd/summary`, section 6). Beside it, two baselines that read
nothing of the file: always refuse, and always the most common voted count. For each other tool
T, pagecount and T are scored on the vote that leaves out both; the files where only one is right
give McNemar's exact test, and one "beats" the other only when p < 0.05.

## Sample

- **Validation (used to build and debug):** the 200 RECAP files in `files.csv`, the 45 damaged
  files from `internal/pdf/damaged_cases_test.go`, and the fixtures in `corpus.txt`.
- **Test:** the 400 files in `test.tsv` (SHA-256 only), fixed on 2026-11-21 by `draw-test.sh`
  with seed `pagecount-test-2026-11-21` from the corpus git repo (`~/data/corpus`) at commit
  `1769b7ff0817b79024bbc7d42335f9b506f728d4`. The pool is every PDF committed under `samples/`
  (except `samples/core/`) and `testdata/`: 1,213 files, 1,211 after removing duplicate bytes
  and validation files. The pool leaves out `samples/core/` (other repos' fixtures, probably
  debugged against), `parsebench/` and `legacy/` (not committed, so not reproducible;
  `parsebench/` is single-page extracts), `recap/` (validation), `invoices/` and `leaks/`.
  Paths are not published because some corpus file names may be personal.
- **What the authors saw of the test set before the run:** its paths and SHA-256 values. No
  tool was run on it and no file was opened. No earlier session in this repo touched
  `~/data/corpus` outside `recap/` (none of the 52 session logs names it). Four rows of the
  corpus's `manifest.tsv`, with page counts, were seen; all four are in `invoices/`, outside
  the pool.

## Tools

The eight in `tools.txt`, at the versions `compare` records in `test-versions.txt`. Three have
moved since the validation run: pdfinfo 26.07.0 → 26.11.0, mutool 1.26.4 → 1.28.6,
gs 10.06.0 → 10.08.0. pagecount is built from the commit the run names.

## Result that would show pagecount wrong

The claim tested is: on PDFs like these, pagecount's result equals the seven-tool vote on at
least 98% of files, and no other tool beats it. It is refuted if either of these holds:

1. the upper end of the 95% Wilson interval for pagecount's right rate is below 98%;
2. some tool T beats pagecount: McNemar p < 0.05 with more files where only T is right.

Every file where pagecount differs from the vote is listed, whether or not the claim survives.

## Runs and spread

The whole test set is run twice. Any tool whose result changes on any file between the runs is
reported with its lowest and highest score.

## After the run

pagecount is not changed in response to test-set results before they are published. If a result
leads to a change, these 400 files become validation files and a new test set is drawn. Every way
the finished test differs from this plan is listed in the results, each with its reason.
