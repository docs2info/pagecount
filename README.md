# pagecount

Prints the page count of a PDF. If the file is damaged but can still be counted, each kind of damage
is reported on stderr and the exit code is 0. If it cannot be counted, nothing is printed and the
exit code is 2.

Like all [docs2info](https://docs2info.com/) programs:

- **Documents stay with you.** It reads one file and sends nothing anywhere.
- **Nothing to operate.** One static binary, no server, no account.
- **Nothing is metered.** Currently open source; never a charge per document or per month.

```console
% go run . three.pdf
three.pdf: 3 pages
```

```sh
go install github.com/docs2info/pagecount@latest
```

```sh
go test ./...
```

`cmd/compare` runs the tools and writes `replication/compare.tsv`; `cmd/summary` reads it and
prints the results; `cmd/corpus` compares pagecount's page count with poppler's pdfinfo on every
PDF listed in `replication/corpus.txt` (`<path> <sha256>` per line; a missing or changed file fails
the run).

`go test -run TestReferenceTools -v ./cmd/compare` shows each tool's version and result on three.pdf.

## Download

Prebuilt binaries for Linux, macOS and Windows (amd64, arm64) are at
<https://github.com/docs2info/pagecount/releases/latest>, as `.tar.gz` (Windows: `.zip`) archives
holding `pagecount` and `LICENSE`. Verify with `checksums.txt` from the same release:
`sha256sum -c --ignore-missing checksums.txt`.

On macOS or Linux:

```sh
tar xzf pagecount_darwin_arm64.tar.gz
xattr -d com.apple.quarantine pagecount 2>/dev/null   # macOS, browser download only
./pagecount FILE.pdf
```

## Results

No file has a human-checked page count, so pagecount's count is checked by agreement with seven
other PDF tools on the same 245 files: 200 RECAP court filings and 45 damaged files written by
the author. On damaged files pagecount returns what most tools return, or refuses on a tie.
`replication/` runs the comparison and holds its inputs and outputs (`replication/README.md`).

**Question.** How many pages does this PDF have? The correct answer is the number of pages a
reader sees when the file is opened in a viewer. pagecount measures that by walking the page tree,
which is what viewers read; on a damaged file it follows what most viewers and PDF tools do
([Damaged files: a choice](#damaged-files-a-choice)). "Refused" is correct when the tools disagree
on what a reader would see.

**Wrong if.** pagecount is wrong if it prints a count that differs from what the majority of the
compared tools show, or prints a count when they tie. Tests:
`TestCountPages` (`internal/pdf/pdf_test.go`), `TestDamaged` (`internal/pdf/damaged_cases_test.go`),
`TestPolicyVote` (`replication/replication_test.go`), and
`go run ./cmd/summary -refusals replication/refusals.tsv FILE.tsv`.

The `cmd/summary` command compares pagecount's output with `replication/refusals.tsv`,
which records the intended result (a count, or refuse) for 32 of the 45 damaged files: the 26 on
which pagecount warns or refuses, so a damage rule decides the result, and 6 it reads with no
warning. The other 13 have no decision because pagecount reads them with no warning and no rule
applies. Run on
`replication/compare.tsv`, section 4 of its output lists each decided file where
pagecount's result differs from the decision, and reports 0 of 32.

**Ground truth.** The ground truth is the page count a viewer shows. pdfium (Chrome) and pdf.js
(Firefox) are viewers; pdfinfo, mutool and gs are the engines of other viewers; qpdf and pdfcpu are
PDF libraries. For the 200 RECAP files every tool that returned a count agrees (mutool refused 1,
pdfcpu 2), so the ground truth is known. For the 45 damaged files the majority result is taken as
ground truth; where the tools tie, it is unknown and pagecount refuses.

**Key result.** 200 RECAP court filings: pagecount agrees with pdfinfo, qpdf, gs, pdf.js and pdfium
on all 200, with mutool on the 199 it counts and pdfcpu on the 198 it counts, and refuses none; 0
disagreements in 200 gives an upper bound of 1.5% (3/200) on the disagreement rate at 95%
confidence. 45 damaged files written by the author: pagecount differs from pdfium on 5 and
refuses 6. On those 5 files the two tools give:

| File                    | pagecount | pdfium |
|-------------------------|-----------|--------|
| `07-typed-intermediate` | refused   | 3      |
| `08-count-high`         | 3         | 7      |
| `11-count-huge-1e9`     | refused   | 3      |
| `35-kids-not-array`     | refused   | 3      |
| `41-count-missing`      | refused   | 3      |

Agreement with other tools shows consistency, not accuracy: the tools could all be wrong together.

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

Every row ran on the same 245 files: the 200 RECAP files and the 45 damaged files
(`replication/summary.txt`, section 1). Count: files where the tool printed a page count.
Agree and Disagree: of the files where both the tool and pagecount printed a count, how many counts
were equal and how many differed; pdfinfo's 0 in 234 gives an upper bound of 1.3% (3/234) at 95%
confidence. Refused: the tool declined with a documented error exit or message. Error: the tool
crashed, timed out, or exited without a count (qpdf and pdf.js on `10-count-negative`, pdf.js on
`21-objstm-bad-n`).

**Sample.** 200 PDFs from RECAP, downloaded from CourtListener (`replication/files.csv` gives each
file's URL) on 2026-10-25, from five named districts (selection: `replication/README.md`). S.D.
Tex. returned none, so the 200 are S.D.N.Y. 106, D.D.C. 43, C.D. Cal. 32, N.D. Ill. 19. The
label "Our observation:" marks a fact we recorded ourselves, with no external source to link. Our
observation: the 200 are 186 distinct byte streams (SHA-256 in `files.csv`); largest file 55 pages,
1,622 pages in all. 45 damaged files written by the author of pagecount
(`internal/pdf/damaged_cases_test.go`). Our observation: Acrobat has no command-line page count, so it
was not run.

**Refusals.** pagecount refused 6 of 245 files (2.4%), all of them damaged files and none of the
200 RECAP files.

| File                    | pdfinfo | mutool  | qpdf    | pdfcpu  | gs      | pdf.js  | pdfium  | Decision in `refusals.tsv` |
|-------------------------|---------|---------|---------|---------|---------|---------|---------|----------------------------|
| `07-typed-intermediate` | 3       | refused | 3       | 2       | 2       | 2       | 3       | refuse: tie                |
| `11-count-huge-1e9`     | 1       | refused | 0       | refused | 3       | 1       | 3       | refuse: tie                |
| `28-encrypted-plain`    | 3       | refused | refused | 3       | refused | refused | refused | refuse: majority refuses   |
| `35-kids-not-array`     | 3       | refused | 3       | refused | refused | 1       | 3       | refuse: tie                |
| `37-root-not-catalog`   | refused | refused | refused | refused | 3       | refused | refused | refuse: majority refuses   |
| `41-count-missing`      | refused | refused | 0       | refused | refused | 3       | 3       | refuse: majority refuses   |

The wrong-refusal rate is 0 of 6: pagecount refused no file on which a majority of tools agreed on
one count, which checks the code against the policy, not against ground truth.

**Known consequences of the policy.**

- A junk `/Kids` entry (a non-dictionary, or a reference to a free or missing object) counts as a
  page (rule 3 below).
- A rebuilt xref can revive a deleted object: the scan keeps the last `N G obj` header for each
  object number, including one a later update freed (rule 1 below).

**Replication.** `replication/versions.txt` gives the exact version of every tool run, pagecount
at `a64b02a`. `replication/README.md` says how to rerun it.

## Performance

Our observation: the benchmark below measures the parser's wall time and bytes allocated per page
on files already in memory, so reading the file is excluded.

```sh
go test -run '^$' -bench . -benchmem ./internal/pdf
```

On an Intel Core i7-9750H (2.60GHz, macOS 15.7, Go 1.26.4):

| Pages  | Per page       | Per file             | Input |
|--------|----------------|----------------------|-------|
|      3 | 5.9 µs, 1.6 KB | 18 µs, 4.8 KB        | `three.pdf` |
| 10,000 | 4.4 µs, 1.1 KB | 44 ms, 11.1 MB       | generated, 100 `/Pages` nodes of 100 pages |
|    0–3 | —              | 1.2–79 µs, 0.5–90 KB | the other 44 damaged files from `TestDamaged` |
|      1 | —              | 30 ms, 12.9 MB       | damaged `05-deep-tree`: 10,000 nested `/Pages` above one page |

`go test ./...` fails if any of these exceeds a per-page ceiling of about 3× the measured value
(`internal/pdf/perf_test.go`; a refused file counts as one page):

| Wall per page | Bytes per page | Input |
|---------------|----------------|-------|
|         16 µs |          4,800 | `three.pdf` |
|         14 µs |          3,300 | 10,000-page file |
|         60 µs |        260,000 | other damaged files |
|        120 ms |     39,000,000 | `05-deep-tree` |

## How it counts and when it refuses

A page is a dictionary reached from the trailer `/Root` → `/Pages`, following `/Kids`, that is not
an inner `/Pages` node; `pagecount` counts those leaves. It reads the cross-reference data (classic
tables, xref streams, object streams, incremental updates); it scans bytes only to rebuild a damaged
xref. It refuses, with exit code 2, rather than guess: encrypted files, no `startxref`, a `/Root`
or `/Pages` that doesn't resolve to a dictionary, an object on the way to the pages that doesn't
parse, a `/Type /Page` node with `/Kids`, an inner node whose `/Kids` is not an array, or a root
`/Pages` with no `/Count`. If the file is damaged but can still be counted, each kind of damage is
reported on stderr and the exit code is 0.

- A page object listed more than once in the tree counts once. Ghostscript counts a leaf listed
  twice in `/Kids` twice (`replication/compare.tsv`, `03-shared-leaf`); pdf.js counts it
  once.
- The spec fixes classic xref entries at 20 bytes ([ISO 32000-1 §7.5.4][iso]), but some writers
  emit 19-byte entries with a one-byte line ending; pagecount reads entries as tokens, so it
  accepts both, and still checks every offset against the object number and generation it points
  at.

## Damaged files: a choice

For a file whose page tree can be walked but whose structure is damaged, `pagecount` returns the
most common result among pdfinfo, mutool, qpdf, pdfcpu, gs, pdf.js and pdfium; a tie means refuse.
This is a choice, not a correctness result. The aim is the number of pages a reader sees;
[pdfium][pdfium] (Chrome's PDF viewer) is the reference for that, and `08-count-high` (pdfium 7, gs
and pdf.js 3) shows viewers can disagree.

The choice is made per file in `replication/refusals.tsv` and implemented as one rule per kind of
damage, so no file is a special case:

1. **Xref.** If an xref offset doesn't hold the object header it names (no header, wrong number or
   wrong generation), or `startxref` or a `/Prev` doesn't land on an xref section, the xref is
   rebuilt by scanning the file for `N G obj`; the last header for a number wins, stream data is
   skipped, and objects in object streams are added. The trailer is the union of every trailer
   and xref stream dictionary found; without a `/Root`, the last `/Type /Catalog` object is used.
   stderr: `xref rebuilt by scan`. A file with no `startxref` at all is still refused.
2. **Root `/Count`.** The walked count is printed. A `/Count` that is not an integer, beyond ±2^53,
   or different from the walk goes to stderr as `/Count N disagrees with walked tree M`. A root
   `/Pages` without `/Count` is refused (`41-count-missing`: pdfinfo, mutool, pdfcpu and gs
   refuse, qpdf 0, pdf.js and pdfium 3: majority refuses, 4 of 7 refuse). `/Count 1e9` is not a
   `/Count` case: `1e9` is not PDF number syntax ([ISO 32000-1 §7.3.3, Numeric Objects][iso]), so
   the `/Pages` object doesn't parse, and an object on the way to the pages that doesn't parse is
   refused (`11-count-huge-1e9`: pdfinfo and pdf.js 1, gs and pdfium 3, a tie).
3. **Page tree.** An inner node is `/Type /Pages`, or has no `/Type` and has `/Kids`. Every other
   `/Kids` entry is one page: a `/Type /Page`, a dictionary of another or no `/Type`, a
   non-dictionary, or a reference to a free or missing object (including a generation the xref
   doesn't hold); a catalog `/Pages` that is such a node makes a one-page document. A `/Kids`
   entry that leads back to its own ancestor is skipped (stderr `cycle in page tree`), so the
   count is the distinct pages reachable. An inner node whose `/Kids` is not an array is refused
   (`35-kids-not-array`: pdfinfo, qpdf and pdfium 3; mutool, pdfcpu and gs refuse; pdf.js 1: a
   tie). A `/Type /Page` node with `/Kids` is refused (`07-typed-intermediate`: pdfinfo and pdfium
   3, gs and pdf.js 2, a tie). A `/Root` that is not a catalog, so has no `/Pages`, is refused
   (`37-root-not-catalog`: only gs counts).
4. **Object streams.** The header is read up to `/N` pairs or the first token that isn't a pair
   of integers; a `/First` outside the decoded data is taken to be where the pairs end.
5. **Encryption.** Encrypted files are refused.

[pdfium]: https://pdfium.googlesource.com/pdfium/
[iso]: https://opensource.adobe.com/dc-acrobat-sdk-docs/pdfstandards/PDF32000_2008.pdf
