# Compatibility-Rule Ledger

This ledger tracks every repair, fallback, and lenient-parsing behavior in `internal/pdf` that
deviates from strict ISO 32000-1 refusal. Its purpose is to make every compatibility branch
auditable, tied to a test and an ablation hook, and backed by explicit evidence before it is
promoted or retired.

**Archive policy:** Existing evidence archives under `replication/` (`compare.tsv`,
`test-compare.tsv`, `arbiter-counts.tsv`, `refusals.tsv`, `summary.txt`, `test-arbiter.txt`) are
immutable snapshots and are never silently overwritten. Every new ablation or re-scoring run writes
to a new tagged file.

**Evidence status vocabulary:**

- `verified`: Directly supported by recorded runs in `replication/` or the branch ablation log.
- `missing`: Not yet isolated or measured in existing corpus or arbiter archives.
- `refuted`: Existing corpus or arbiter evidence shows zero real-file benefit (or contradicts the
  rule's safety/accuracy goal).

---

## Ledger Summary

| Rule ID | Status | Location | RECAP (200) | Damaged (45) | Held-out / Arbiter (400) | Strict ablation |
|---------|--------|----------|-------------|--------------|--------------------------|-----------------|
| `COMPAT-XREF-SCAN` | `retired` | `xref.go` (`rebuild`, `headerBefore`), `pages.go` (`CountPages`) | `refuted` (0/200) | `verified` (5 cases; revives deleted objs) | `verified` (3 `testdata/` fixtures; 1 unscored `samples/` file) | `verified` (`af28760`) |
| `COMPAT-TRAILER-UNION` | `retired` | `xref.go` (`rebuild`) | `refuted` (0/200) | `missing` | `missing` | `verified` (`af28760`) |
| `COMPAT-CATALOG-FALLBACK` | `retired` | `xref.go` (`rebuild`) | `refuted` (0/200) | `missing` | `verified` (2 synthetic `testdata/` fixtures; 0 `samples/`) | `verified` (`af28760`) |
| `COMPAT-WARN-COUNT-DISAGREE` | `active` | `pages.go` (`count`) | `refuted` (0/200) | `verified` (6 cases) | `verified` (1 scored `testdata/` fixture: arbiter=1, vote=3) | `missing` |
| `COMPAT-WARN-CYCLE` | `active` | `pages.go` (`walk`) | `refuted` (0/200) | `verified` (1 case) | `missing` | `missing` |
| `COMPAT-WARN-NON-DICT-KID` | `active` | `pages.go` (`walk`) | `refuted` (0/200) | `verified` (4 cases) | `refuted` (1 unscored `samples/` file: arbiter=`unknown` due to dangling kids) | `missing` |
| `COMPAT-WARN-UNTYPED-INNER` | `active` | `pages.go` (`walk`) | `refuted` (0/200) | `missing` (unit test only) | `missing` | `missing` |
| `COMPAT-WARN-ROOT-NOT-PAGES` | `active` | `pages.go` (`walk`) | `refuted` (0/200) | `verified` (1 case) | `missing` | `missing` |
| `COMPAT-WARN-LEAF-TYPE` | `active` | `pages.go` (`walk`) | `refuted` (0/200) | `verified` (1 case) | `missing` | `missing` |
| `COMPAT-WARN-OBJSTM-N` | `active` | `objstm.go` (`loadObjStm`) | `refuted` (0/200) | `verified` (1 case) | `missing` | `missing` |
| `COMPAT-WARN-OBJSTM-FIRST` | `active` | `objstm.go` (`loadObjStm`) | `refuted` (0/200) | `verified` (1 case) | `missing` | `missing` |
| `COMPAT-SILENT-ZLIB-EOF` | `active` | `objstm.go` (`decodeStream`) | `missing` | `missing` (unit test only) | `missing` | `missing` |
| `COMPAT-SILENT-STREAM-CR` | `active` | `object.go` (`parseIndirect`) | `missing` | `verified` (1 case: `33-cr-only-eol`) | `missing` | `missing` |
| `COMPAT-SILENT-XREF-19BYTE` | `active` | `xref.go` (`readTable`) | `missing` | `verified` (1 case: `34-xref-19-byte`) | `missing` | `missing` |

The machine-checked table lives in [`docs/compat.go`](docs/compat.go) and is enforced by
`go test ./docs` ([`docs/compat_test.go`](docs/compat_test.go)), which verifies that every
`d.warn(...)` call and tracked tolerance in `internal/pdf/*.go` is registered here, every
registered test exists, and no retired symbol is reintroduced without updating this ledger.

---

## Detailed Rule Entries

### 1. Xref Repair & Fallback (Retired at `af28760`)

#### `COMPAT-XREF-SCAN` — Xref rebuild by scanning for `N G obj` headers

- **Status:** `retired` (`af28760`; previously active on `scientific-method` at `c7a5c09`).
- **Behavior:** On unreadable `startxref`/`/Prev` or `errXrefDamaged` (missing header, wrong object
  number, wrong generation), scanned the full byte slice for `N G obj` headers via `headerBefore`,
  kept the last header per object number, skipped `stream..endstream`, and reloaded `/Type /ObjStm`
  streams. Emitted warning `xref rebuilt by scan`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` RECAP court filings trigger `rebuild()` (200 counted,
    0 warnings).
  - `Damaged (45)`: **`verified`** (policy vote) — `13-xref-wrong-offset`, `14-xref-wrong-gen`,
    `23-startxref-off-by-3`, `24-two-eof`, `45-xref-revived-deleted` in `replication/refusals.tsv`.
    However, `45-xref-revived-deleted` explicitly documents a semantic hazard: scanning ignores
    free entries and revives deleted objects.
  - `Held-out / Arbiter (400)`: **`verified`** (narrowly — 4/400 files emitted
    `xref rebuilt by scan`, and **0 / 380 scored real PDFs** required it):
    - `testdata/bug_664284.pdf` (`6fffce13...`): **synthetic/malformed regression fixture** —
      arbiter=`1` (`scan`, `no "N G obj" at offset 800`).
    - `testdata/trailer_as_hexstring.pdf` (`731e6dbf...`): **synthetic/malformed regression
      fixture** — arbiter=`1` (`scan-catalog`), 7-tool vote=`REFUSED`.
    - `testdata/trailer_unterminated.pdf` (`7c4227c1...`): **synthetic/malformed regression
      fixture** — arbiter=`1` (`scan-catalog`; pdf.js, pdfium, and pdfcpu refuse).
    - `samples/2739771.pdf` (`75bd0033...`): **real PDF** — corrupted xref plus 2 dangling
      page-tree kids; arbiter=`unknown` (excluded from the 390 scored files), 7-tool vote=`149`.
  - `Strict ablation`: **`verified`** (`af28760`):
    - Non-test NCLOC (`internal/pdf`): `1,282 → 1,132` (−150, −11.7%)
    - Zero regressions on real scored documents (`0 / 200` RECAP, `0 / 380` arbiter-scored held-out
      PDFs) and eliminates the `45-xref-revived-deleted` object-revival hazard in favor of clean
      refusal.
- **Tests:** `TestDamaged` (`13-xref-wrong-offset`, `14-xref-wrong-gen`, `23-startxref-off-by-3`,
  `24-two-eof`, `45-xref-revived-deleted`), `TestDamagedXref`, `TestXRefStreamWidths`.
- **Ablation hook:** `git diff c7a5c09..af28760 -- internal/pdf/xref.go internal/pdf/pages.go`
  (compare `scientific-method` vs. `simplify-strict`).

#### `COMPAT-TRAILER-UNION` — Trailer unioning across xref streams and classic trailers

- **Status:** `retired` (`af28760`; previously active on `scientific-method` at `c7a5c09`).
- **Behavior:** During `rebuild()`, scanned all classic `trailer` dicts and collected all
  `/Type /XRef` stream dicts, then merged `xrefDicts` followed by `trailers` into `d.trailer`
  (later keys winning).
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`missing`** — no case in `replication/refusals.tsv` requires merging keys
    across multiple trailers or xref streams.
  - `Held-out / Arbiter (400)`: **`missing`** — none of the 4 rebuilt held-out files require
    multi-trailer unioning (`bug_664284.pdf` has one trailer; `trailer_as_hexstring.pdf` and
    `trailer_unterminated.pdf` have no valid trailer dictionary at all).
  - `Strict ablation`: **`verified`** (retired together with `COMPAT-XREF-SCAN`).
- **Tests:** `TestXRefStreamWidths` (`objstm-bad-startxref`), `TestDamagedXref`.
- **Ablation hook:** `git diff c7a5c09..af28760 -- internal/pdf/xref.go` (`L175-L192` of `c7a5c09`).

#### `COMPAT-CATALOG-FALLBACK` — Last `/Type /Catalog` fallback when `/Root` is absent

- **Status:** `retired` (`af28760`; previously active on `scientific-method` at `c7a5c09`).
- **Behavior:** During `rebuild()`, recorded the last object whose dictionary had `/Type /Catalog`
  and assigned it to `d.trailer["Root"]` when the unioned trailer lacked `/Root`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`missing`** — exercised only by a synthetic unit test (`TestRebuildXref`),
    not in `replication/refusals.tsv`.
  - `Held-out / Arbiter (400)`: **`verified`** (synthetic fixtures only) — triggered on 2 malformed
    `testdata/` parser-regression PDFs (`trailer_as_hexstring.pdf`, `trailer_unterminated.pdf`,
    both marked `scan-catalog` in `replication/arbiter-counts.tsv`; note that for
    `trailer_as_hexstring.pdf` the 7-tool vote was `REFUSED`). `0` real `samples/` files triggered
    it (`refuted` on non-synthetic documents).
  - `Strict ablation`: **`verified`** (retired together with `COMPAT-XREF-SCAN`).
- **Tests:** `TestDamagedXref` (formerly `TestRebuildXref/catalog found without /Root`).
- **Ablation hook:** `git diff c7a5c09..af28760 -- internal/pdf/xref.go` (`L158-L160`, `L196-L201` of `c7a5c09`).

---

### 2. Active Damage-Warning Rules (`d.warn` in `internal/pdf`)

#### `COMPAT-WARN-COUNT-DISAGREE` — Walked count overrides wrong/real/overflow root `/Count`

- **Status:** `active` (`internal/pdf/pages.go`, `(*document).count`).
- **Warning:** `"/Count %s disagrees with walked tree %d"`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`verified`** — `08-count-high`, `09-count-zero`, `10-count-negative`,
    `11-count-huge`, `39-count-real`, `40-count-overflow` (all majority counts `3` in `refusals.tsv`).
  - `Held-out / Arbiter (400)`: **`verified`** — `testdata/document_aactions.pdf` (`07a799be...`)
    has `/Count 3` with 1 walked page; arbiter=`1` (`xref`, `root /Count is 3; object scan walk gives 1`),
    whereas the 7-tool vote was `3` (pdfinfo/qpdf/pdfium trusted `/Count`). This is the strongest
    real arbiter-verified justification for walking + warning over trusting `/Count`.
  - `Strict ablation`: **`missing`** (isolated ablation not yet run).
- **Tests:** `TestRootCount`, `TestDamaged`.
- **Ablation hook:** Refusal toggle at `internal/pdf/pages.go:count` (`asInt(cv)` / `c != walked` / `!isNumber(cv)` check).

#### `COMPAT-WARN-CYCLE` — Skip ancestor cycles in `/Kids`

- **Status:** `active` (`internal/pdf/pages.go`, `(*document).walk`).
- **Warning:** `"cycle in page tree"`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`verified`** — `04-cycle` (majority counts `3` in `refusals.tsv`).
  - `Held-out / Arbiter (400)`: **`missing`** — `0 / 400` triggered in ablation check.
  - `Strict ablation`: **`missing`**.
- **Tests:** `TestTreeDamage`, `TestDamaged` (`04-cycle`).
- **Ablation hook:** Replace `d.warn("cycle in page tree"); return nil` with an error return at `internal/pdf/pages.go:walk`.

#### `COMPAT-WARN-NON-DICT-KID` — Count non-dictionary, missing, free, or stale-gen kid as 1 page

- **Status:** `active` (`internal/pdf/pages.go`, `(*document).walk`).
- **Warning:** `"page tree: kid %s is not a dictionary; counted as a page"`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`verified`** — `27-free-list-kid`, `36-kid-not-dict`, `42-stale-gen-after`,
    `43-stale-gen-before` (all majority counts in `refusals.tsv`).
  - `Held-out / Arbiter (400)`: **`refuted`** — triggered on 1 real file (`samples/2739771.pdf`,
    `75bd0033...`, 2 dangling kids), where the arbiter explicitly declined to score it
    (`unknown`, `dangling page-tree kids: walk with them as null gives 147, root /Count is 149`),
    highlighting that counting dangling kids as pages is a heuristic rather than spec ground truth.
  - `Strict ablation`: **`missing`**.
- **Tests:** `TestTreeDamage`, `TestDamaged` (`27-free-list-kid`, `36-kid-not-dict`, `42-stale-gen-after`, `43-stale-gen-before`).
- **Ablation hook:** Replace `!ok` (`v.(Dict)`) warn-and-increment branch with refusal at `internal/pdf/pages.go:walk` (also deletes `kidString`).

#### `COMPAT-WARN-UNTYPED-INNER` — Walk `/Kids`-bearing dict with missing `/Type` as `/Pages`

- **Status:** `active` (`internal/pdf/pages.go`, `(*document).walk` + `isInner`).
- **Warning:** `"page tree: node with /Kids has no /Type; walked as /Pages"`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`missing`** — tested only in `TestTreeDamage`, not in the 45 `damagedCases`.
  - `Held-out / Arbiter (400)`: **`missing`** — `0 / 400` triggered.
  - `Strict ablation`: **`missing`**.
- **Tests:** `TestTreeDamage` (`untyped node with /Kids is inner`).
- **Ablation hook:** Simplify `isInner` to `typ == Name("Pages")` at `internal/pdf/pages.go:isInner`.

#### `COMPAT-WARN-ROOT-NOT-PAGES` — Count non-`/Pages` catalog `/Pages` target as 1 page

- **Status:** `active` (`internal/pdf/pages.go`, `(*document).walk`).
- **Warning:** `"catalog /Pages is not a /Pages node; counted as one page"`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`verified`** — `38-pages-ref-to-leaf` (majority counts `1` in `refusals.tsv`).
  - `Held-out / Arbiter (400)`: **`missing`** — `0 / 400` triggered.
  - `Strict ablation`: **`missing`**.
- **Tests:** `TestTreeDamage` (`root is a page`), `TestDamaged` (`38-pages-ref-to-leaf`).
- **Ablation hook:** Refuse `root && !isInner(...)` at `internal/pdf/pages.go:walk`.

#### `COMPAT-WARN-LEAF-TYPE` — Count leaf dict with missing or non-`/Page` `/Type` as 1 page

- **Status:** `active` (`internal/pdf/pages.go`, `(*document).walk`).
- **Warning:** `"page tree: node with /Type %s counted as a page"`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`verified`** — `06-untyped-leaf` (majority counts `3` in `refusals.tsv`).
  - `Held-out / Arbiter (400)`: **`missing`** — `0 / 400` triggered.
  - `Strict ablation`: **`missing`**.
- **Tests:** `TestTreeDamage` (`other /Type is a page`), `TestDamaged` (`06-untyped-leaf`).
- **Ablation hook:** Refuse `typ != Name("Page")` in `default:` at `internal/pdf/pages.go:walk` (also deletes `typeName`).

#### `COMPAT-WARN-OBJSTM-N` — Read partial `/ObjStm` header up to first non-pair

- **Status:** `active` (`internal/pdf/objstm.go`, `(*document).loadObjStm`).
- **Warning:** `"object stream %d: header holds %d of /N %d pairs"`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`verified`** — `21-objstm-bad-n` (majority counts `3` in `refusals.tsv`).
  - `Held-out / Arbiter (400)`: **`missing`** — `0 / 400` triggered.
  - `Strict ablation`: **`missing`**.
- **Tests:** `TestObjStmHeader`, `TestDamaged` (`21-objstm-bad-n`).
- **Ablation hook:** Return an error when `err1 != nil || err2 != nil` in header loop at `internal/pdf/objstm.go:loadObjStm`.

#### `COMPAT-WARN-OBJSTM-FIRST` — Start `/ObjStm` objects after header when `/First` is out of range

- **Status:** `active` (`internal/pdf/objstm.go`, `(*document).loadObjStm`).
- **Warning:** `"object stream %d: /First outside the data; objects taken to start after the header"`.
- **Evidence:**
  - `RECAP (200)`: **`refuted`** — `0 / 200` triggered.
  - `Damaged (45)`: **`verified`** — `22-objstm-bad-first` (majority counts `3` in `refusals.tsv`).
  - `Held-out / Arbiter (400)`: **`missing`** — `0 / 400` triggered.
  - `Strict ablation`: **`missing`**.
- **Tests:** `TestObjStmHeader`, `TestDamaged` (`22-objstm-bad-first`).
- **Ablation hook:** Refuse `badFirst` immediately at `internal/pdf/objstm.go:loadObjStm`.

---

### 3. Active Silent Syntax Tolerances (No `d.warn`)

#### `COMPAT-SILENT-ZLIB-EOF` — Tolerate truncated zlib trailer (`io.ErrUnexpectedEOF`)

- **Status:** `active` (`internal/pdf/objstm.go`, `decodeStream`).
- **Evidence:** `RECAP (200)`: `missing`; `Damaged (45)`: `missing` (unit test `TestDecodeStream/no-trailer` only); `Held-out / Arbiter (400)`: `missing`; `Strict ablation`: `missing`.
- **Tests:** `TestDecodeStream` (`no-trailer`).
- **Ablation hook:** Drop `!errors.Is(err, io.ErrUnexpectedEOF)` guard at `internal/pdf/objstm.go:decodeStream`.

#### `COMPAT-SILENT-STREAM-CR` — Tolerate lone `\r` EOL after `stream` keyword

- **Status:** `active` (`internal/pdf/object.go`, `parseIndirect`).
- **Evidence:** `RECAP (200)`: `missing`; `Damaged (45)`: `verified` (`33-cr-only-eol`); `Held-out / Arbiter (400)`: `missing`; `Strict ablation`: `missing`.
- **Tests:** `TestStreamEOL` (`cr`), `TestDamaged` (`33-cr-only-eol`).
- **Ablation hook:** Require `\r\n` or `\n` after `"stream"` at `internal/pdf/object.go:parseIndirect`.

#### `COMPAT-SILENT-XREF-19BYTE` — Accept 19-byte classic xref entries via token parsing

- **Status:** `active` (`internal/pdf/xref.go`, `(*document).readTable`).
- **Evidence:** `RECAP (200)`: `missing`; `Damaged (45)`: `verified` (`34-xref-19-byte`); `Held-out / Arbiter (400)`: `missing`; `Strict ablation`: `missing`.
- **Tests:** `TestDamaged` (`34-xref-19-byte`).
- **Ablation hook:** Enforce fixed 20-byte line records in `internal/pdf/xref.go:readTable` (unlikely to simplify code; token parsing is already simpler).

---

## Follow-Up Runs Required to Promote or Retire Each Entry

Promotion rule: keep a compatibility rule only if strict-vs-compat ablation shows real-document
accuracy gain on non-synthetic PDFs (RECAP, held-out `samples/`, or broader corpora) confirmed by
an independent arbiter and covered by explicit regression tests. Retire (replace with clean refusal)
if real-document benefit is zero or it causes semantic miscounts (such as reviving deleted objects).

### A. Strict vs. Compat Ablation (per rule or rule group)

Build both the baseline (`compat`) binary and the candidate (`strict`) binary with the rule's
`AblationHook` toggled, and run both across:
1. **200 RECAP files** (`~/data/corpus/recap/*.pdf`)
2. **400 held-out test files** (`replication/test-paths.tsv` under `~/data/corpus/`)

Record, per rule, exact counts of: `(changed page count, newly refused, warnings removed)` split
by `recap/`, `samples/` (real documents), and `testdata/` (synthetic parser regressions).

- **Measured for `COMPAT-XREF-SCAN`, `COMPAT-TRAILER-UNION`, `COMPAT-CATALOG-FALLBACK`:**
  `0 / 200` on RECAP and `4 / 400` on held-out (`3` synthetic `testdata/` fixtures + `1` unscored
  `samples/` file; `0 / 380` arbiter-scored real documents).
- **Needed for the 8 active damage-warning rules and 3 silent-tolerance rules:**
  Toggle each rule's `AblationHook` individually (starting with `COMPAT-SILENT-ZLIB-EOF`,
  `COMPAT-SILENT-STREAM-CR`, and the 5 `walk` warning rules) across RECAP and the held-out corpus
  to replace every `missing` cell above with exact counts.

### B. Corpus & Arbiter Re-Scoring (Append-Only)

Never overwrite `replication/compare.tsv`, `replication/test-compare.tsv`, or
`replication/arbiter-counts.tsv`. Instead, run into new tagged outputs:

```sh
# Held-out 400-file re-score against the immutable arbiter (replication/arbiter-counts.tsv):
go run ./cmd/compare -o replication/test-compare-<tag>.tsv ...
go run ./cmd/summary -arbiter replication/arbiter-counts.tsv \
  replication/test-compare-<tag>.tsv > replication/test-arbiter-<tag>.txt
```

Report:
- Scored arbiter agreement (`k / 380` non-encrypted files and per-producer 95% upper bound)
- Exact list of files where strict refuses what compat counted, split by `samples/` vs. `testdata/`
- Whether any refusal is a wrong count vs. a clean refusal (exit code 2)

### C. CI Enforcement

Run `go test ./...` (including `go test ./docs`), which enforces:
- Every `d.warn(...)` in `internal/pdf/*.go` is registered as an `active` rule in `docs/compat.go`.
- Every rule ID is in bidirectional sync between `docs/compat.go` and `COMPATIBILITY.md`.
- Every rule's `TestName` exists in `internal/pdf/*_test.go`.
- No `retired` rule's `RetiredSymbol` reappears in `internal/pdf/*.go`.
