# replication

This directory runs the comparison of pagecount with seven other PDF tools and holds its inputs
and outputs. `plan.md` is the plan for the held-out test set. It was written after the
validation results below, which no plan covers.

## What run.sh does

`run.sh` builds pagecount from `HEAD`, runs the eight tools (pagecount, pdfinfo, mutool, qpdf,
pdfcpu, gs, pdf.js, pdfium) on every file in `files.csv`, and writes `compare.tsv`, `summary.txt`
and `versions.txt` here. Before the run it checks every file against its SHA-256 in `files.csv`.
If any tool cannot run, the run fails and names it.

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
  `run` line gives the run date. Six sections:
  1. per tool: count, agree and disagree with pagecount, refused, error;
  2. files where two tools give different counts;
  3. pagecount's refusals, with the other tools' results and the wrong-refusal rate;
  4. decided files where pagecount's result differs from `refusals.tsv`;
  5. files where the policy vote (`compare.Vote`) differs from `refusals.tsv`, or where there is
     no decision and the tools disagree;
  6. per group of files (`recap`, `damaged`, all), each score against the vote with its count and
     95% Wilson interval, the always-refuse and most-common-count baselines, and McNemar-paired
     comparisons of pagecount with each tool.

  `summary.txt` was regenerated on 2026-11-21 from the unchanged `compare.tsv` to add section 6.
  Sections 1–5 are byte-for-byte the same as the run of 2026-11-09.
- `versions.txt`: `tool	version` for each tool run.

## The held-out test set

- `test.tsv`: the 400 test files by SHA-256, header `sha256`. `draw-test.sh` draws them from the
  corpus git repo (`CORPUS_DIR`) and also writes `test-paths.tsv` (gitignored), which maps each
  SHA-256 to its local path. No corpus path is published.
- `run-test.sh`: runs the eight tools on the test set twice. It writes `test-compare.tsv` and
  `test-compare-2.tsv` (in these, files are named `test/SHA256.pdf`), plus `test-versions.txt`,
  `test-summary.txt` (`cmd/summary` on run 1) and `test-spread.txt` (per tool, the files whose
  result differs between the runs).
- `arbiter-counts.tsv`: page counts for the 400 test files by SHA-256 (header sha256, pages,
  method, note), made by a Claude session that saw no tool's output. Copied unchanged from
  go3-pdfium commit `17fc682acf0fdee4948d5f0dc79c726d5e7f2fe5`, file
  `arbiter/pagecount-s3/counts.tsv`, sha256
  `5cb85c424593bc6bd2efc973b04ca78e5e4f6ec5a07b4b480c36998c41b700b7`.
- `test-arbiter.txt`: section 7 of
  `go run ./cmd/summary -arbiter replication/arbiter-counts.tsv replication/test-compare.tsv`,
  every tool scored against the arbiter beside the vote.
- `producers.sh`: counts the producer families of the 380 test files the arbiter counted and
  pagecount did not refuse (pdfinfo's Producer field, grouped by the rule in its header), and
  prints each family with its file count, then P and the per-producer bound. `producers.txt` is
  its output. Only family names and counts are published.
- `false-alarm.txt`: the command, commit and result of 300 deliberate runs of the full test suite
  on unchanged code, which bound the suite's false-alarm rate.
- `faults.sh`: plants the fault each README "Wrong if" check looks for, one at a time, and shows
  that check failing.

```sh
CORPUS_DIR=~/data/corpus replication/draw-test.sh
CORPUS_DIR=~/data/corpus replication/run-test.sh
CORPUS_DIR=~/data/corpus replication/producers.sh > replication/producers.txt
replication/faults.sh
```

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

## Archived comparison and verification tables

The tables below are historical snapshots recorded on the pre-strict (`scientific-method`) parser
before `af28760` retired xref scan/rebuild (see [`COMPATIBILITY.md`](../COMPATIBILITY.md) for the
immutable-archive policy and strict ablation delta).

### Held-out test set (400 files, `fb0de40`, 2026-11-21)

**Plan result (seven-tool vote):** refuted. The pre-registered plan (`plan.md`) claimed pagecount
would match the seven-tool vote on at least 98% of files and that no other tool would beat it. Six
of the seven tools beat pagecount on these files (`test-summary.txt`, listed by SHA-256 in
`test.tsv`).

| Scorer                            | Right | Rate (95% interval)    |
|-----------------------------------|------:|------------------------|
| pagecount                         | 388   | 97.0% (94.8% to 98.3%) |
| baseline: always refuse           | 10    | 2.5% (1.4% to 4.5%)    |
| baseline: always 1 page           | 56    | 14.0% (10.9% to 17.7%) |

Paired with each other tool on the vote of the six that are neither (only pagecount right, only the
other right, McNemar p): pdfinfo 0, 11, p = 0.001; mutool 2, 10, p = 0.04; qpdf 0, 10, p = 0.002;
gs 0, 10, p = 0.002; pdf.js 1, 11, p = 0.006; pdfium 1, 11, p = 0.006. Against pdfcpu (5, 11,
p = 0.21) the gap is within noise.

pagecount differed from the vote on 12 files: 10 encrypted files counted by all seven other tools,
1 file where `/Count` is 3 and the walked tree has 1 page (`07a799be…`), and 1 file where pagecount
counted 1 and four tools refused (`731e6dbf…`). pagecount refused 19 of 400 files (4.8%, 95%
interval 3.1% to 7.3%). Run-to-run spread between `test-compare.tsv` and `test-compare-2.tsv` was
0 for every tool (`test-spread.txt`).

**Against the blind arbiter (390 scored files, `test-arbiter.txt`):**

| Scorer    | Arbiter: right | Rate (95% interval)      | Vote: right | Rate (95% interval)    |
|-----------|---------------:|--------------------------|------------:|------------------------|
| pagecount | 380            | 97.4% (95.3% to 98.6%)   | 378         | 96.9% (94.7% to 98.2%) |
| pdfinfo   | 388            | 99.5% (98.1% to 99.9%)   | 388         | 99.5% (98.1% to 99.9%) |
| mutool    | 387            | 99.2% (97.8% to 99.7%)   | 387         | 99.2% (97.8% to 99.7%) |
| qpdf      | 389            | 99.7% (98.6% to 100.0%)  | 388         | 99.5% (98.1% to 99.9%) |
| pdfcpu    | 383            | 98.2% (96.3% to 99.1%)   | 384         | 98.5% (96.7% to 99.3%) |
| gs        | 390            | 100.0% (99.0% to 100.0%) | 388         | 99.5% (98.1% to 99.9%) |
| pdf.js    | 388            | 99.5% (98.1% to 99.9%)   | 387         | 99.2% (97.8% to 99.7%) |
| pdfium    | 387            | 99.2% (97.8% to 99.7%)   | 387         | 99.2% (97.8% to 99.7%) |

Paired with pagecount against the arbiter (only pagecount right, only the other right, McNemar p):
pdfinfo 2, 10, p = 0.04; qpdf 1, 10, p = 0.01; gs 0, 10, p = 0.002; pdf.js 2, 10, p = 0.04. mutool
(3, 10, p = 0.09), pdfium (3, 10, p = 0.09), and pdfcpu (7, 10, p = 0.63) were within noise. All 10
of pagecount's misses were encrypted files it refused. The arbiter left 10 files unknown (7 encrypted
with user password `test123`, 1 encrypted unreadable, 1 with no `/Pages`, 1 with dangling kids);
including the 7 `test123` counts gives pagecount 380 / 397 = 95.7% (93.2% to 97.3%).

### Validation set (245 files: 200 RECAP + 45 damaged, `a64b02a`)

200 RECAP court filings (186 distinct byte streams, largest 55 pages, 1,622 pages total; S.D.N.Y.
106, D.D.C. 43, C.D. Cal. 32, N.D. Ill. 19) plus 45 author-written damaged files
(`internal/pdf/damaged_cases_test.go`, `summary.txt`). On the 200 RECAP files, pagecount agreed
with every counting tool with 0 disagreements (0%, 95% interval 0% to 1.9%) and 0 refusals. On the
45 damaged files, pagecount differed from pdfium on 5 and refused 6:

| File                    | pagecount | pdfium |
|-------------------------|-----------|--------|
| `07-typed-intermediate` | refused   | 3      |
| `08-count-high`         | 3         | 7      |
| `11-count-huge-1e9`     | refused   | 3      |
| `35-kids-not-array`     | refused   | 3      |
| `41-count-missing`      | refused   | 3      |

Per-tool summary across all 245 files (`summary.txt`, section 1):

| Tool      | Count | Agree | Disagree | Refused | Error |
|-----------|------:|------:|---------:|--------:|------:|
| pagecount |   239 |     — |        — |       6 |     0 |
| pdfinfo   |   238 |   234 |        0 |       7 |     0 |
| mutool    |   232 |   232 |        0 |      13 |     0 |
| qpdf      |   241 |   232 |        5 |       3 |     1 |
| pdfcpu    |   225 |   222 |        1 |      20 |     0 |
| gs        |   242 |   238 |        1 |       3 |     0 |
| pdf.js    |   241 |   234 |        3 |       2 |     2 |
| pdfium    |   243 |   238 |        1 |       2 |     0 |

Scores against the seven-tool vote, with baselines (`summary.txt`, section 6):

| Files   | Scorer                         | Right   | Rate (95% interval)    |
|---------|--------------------------------|--------:|------------------------|
| all 245 | pagecount                      | 245     | 100% (98.5% to 100%)   |
| all 245 | baseline: always refuse        | 6       | 2.4% (1.1% to 5.2%)    |
| all 245 | baseline: always 1 page        | 58      | 23.7% (18.8% to 29.4%) |
| 45      | pagecount, damaged only        | 45      | 100% (92.1% to 100%)   |
| 45      | baseline: always 3, damaged    | 33      | 73.3% (59.0% to 84.0%) |

Refusals (6 of 245 files = 2.4%, 95% interval 1.1% to 5.2%; wrong-refusal rate 0 of 6, 95% interval
0% to 39.0%):

| File                    | pdfinfo | mutool  | qpdf    | pdfcpu  | gs      | pdf.js  | pdfium  | Decision in `refusals.tsv` |
|-------------------------|---------|---------|---------|---------|---------|---------|---------|----------------------------|
| `07-typed-intermediate` | 3       | refused | 3       | 2       | 2       | 2       | 3       | refuse: tie                |
| `11-count-huge-1e9`     | 1       | refused | 0       | refused | 3       | 1       | 3       | refuse: tie                |
| `28-encrypted-plain`    | 3       | refused | refused | 3       | refused | refused | refused | refuse: majority refuses   |
| `35-kids-not-array`     | 3       | refused | 3       | refused | refused | 1       | 3       | refuse: tie                |
| `37-root-not-catalog`   | refused | refused | refused | refused | 3       | refused | refused | refuse: majority refuses   |
| `41-count-missing`      | refused | refused | 0       | refused | refused | 3       | 3       | refuse: majority refuses   |

The earlier comparison history snapshots (2026-11-07 through 2026-11-09) were pruned from the
working tree in `49b178e` and remain preserved in git history at tag `archive/pre-cleanup`.

### Planted-fault checks (`faults.sh`)

Each "Wrong if" check (`TestCountPages`, `TestDamaged`, `TestPolicyVote`, and `cmd/summary` section
4) passes on unmutated code and fails when its fault is planted by `replication/faults.sh`:

| Check             | Planted fault                                                | Failure shown                          |
|-------------------|--------------------------------------------------------------|----------------------------------------|
| `TestCountPages`  | every count one too high                                     | `three.pdf: got 4 … want 3`            |
| `TestDamaged`     | a root `/Pages` with no `/Count` is counted, not refused     | `41-count-missing: got 3 … want error` |
| `TestPolicyVote`  | `compare.tsv` has pagecount printing 3 on `41-count-missing` | `pagecount 3, policy REFUSED`          |
| `summary` sect. 4 | the same `compare.tsv`                                       | `32 decided, 1 differ`                 |

### Performance benchmark and ceilings (`internal/pdf/perf_test.go`)

Measured on an Intel Core i7-9750H (2.60 GHz, macOS 15.7, Go 1.26.4) with
`go test -run '^$' -bench . -benchmem ./internal/pdf`:

| Pages  | Per page       | Per file             | Input |
|--------|----------------|----------------------|-------|
|      3 | 5.9 µs, 1.6 KB | 18 µs, 4.8 KB        | `three.pdf` |
| 10,000 | 4.4 µs, 1.1 KB | 44 ms, 11.1 MB       | generated, 100 `/Pages` nodes of 100 pages |
|    0–3 | —              | 1.2–79 µs, 0.5–90 KB | the other 44 damaged files from `TestDamaged` |
|      1 | —              | 30 ms, 12.9 MB       | damaged `05-deep-tree`: 10,000 nested `/Pages` above one page |

Per-page ceilings enforced by `TestPerformanceCeiling` (about 3× measured; a refused file counts as
one page):

| Wall per page | Bytes per page | Input |
|---------------|----------------|-------|
|         16 µs |          4,800 | `three.pdf` |
|         14 µs |          3,300 | 10,000-page file |
|         60 µs |        260,000 | other damaged files |
|        120 ms |     39,000,000 | `05-deep-tree` |
