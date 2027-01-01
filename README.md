# pagecount

Prints the page count of a PDF (exit `0`, with any damage warnings on stderr), or refuses safely
(exit `2`) when it cannot count.

- **Documents stay with you.** Reads one local file; no networking code (`nonet_test.go`).
- **Nothing to operate.** One static binary, no server, no account.
- **Nothing is metered.** Open source; no charge per document or per month.

```console
% go run . three.pdf
three.pdf: 3 pages
```

```sh
go install github.com/docs2info/pagecount@latest
```

Prebuilt Linux, macOS, and Windows binaries (`amd64`, `arm64`) with `checksums.txt` are published
at <https://github.com/docs2info/pagecount/releases/latest>.

## Repository map

| Path | Role |
|---|---|
| `main.go`, `nonet_test.go` | CLI entry point and `TestNoNet` (enforces zero `net*` dependencies) |
| `internal/pdf/` | Standard-library-only PDF parser and page counter (`internal/pdf/README.md`) |
| `docs/` | Machine-checked compatibility ledger (`compat.go`, `compat_test.go`) |
| `cmd/compare/`, `cmd/summary/`, `internal/compare/` | Eight-tool comparison runner, Wilson/McNemar/arbiter scoring, build-tagged external-tool tests (`//go:build tools`) |
| `replication/` | Immutable validation, held-out, and arbiter archives plus scripts |
| `Makefile`, `.github/workflows/release.yml` | Local and CI test/vet gates and cross-platform release archives |

## How `internal/pdf` counts

`pdf.CountPages` runs a four-step pipeline over the file bytes (standard library only):

1. **Lex (`lexer.go`)** — Tokenize PDF bytes into names, numbers, strings, keywords, arrays, and
   dictionaries (ISO 32000-1 §7.2).
2. **Parse objects & streams (`object.go`, `objstm.go`)** — Parse direct and indirect objects and
   decode `/FlateDecode` streams (with TIFF/PNG predictors) under a 256 MiB document-wide decoded
   budget, nesting cap (`maxDepth = 256`), and self-reference guards.
3. **Load cross-references & decrypt (`xref.go`, `crypt.go`)** — Locate `startxref` in the final
   1024 bytes, follow `/Prev` across classic tables, xref streams, and hybrid `/XRefStm`, and
   resolve objects by offset, number, and generation. Bounded local recovery handles shifted
   `startxref` offsets within `[-16, +64]` bytes (`COMPAT-WARN-XREF-NEARBY`) and classic tables
   with unusable trailers via the highest-numbered indexed `/Type /Catalog`
   (`COMPAT-WARN-XREF-CATALOG`), preserving free entries without full-file scanning. Empty-password
   `/Filter /Standard` PDFs (V=1/R=2, V=2/R=3, and V=4/R=4 RC4/AES-128; ISO 32000-1 §7.6) are
   decrypted; non-empty user passwords, unsupported encryption schemes, and other unreadable or
   mismatched xrefs are refused cleanly.
4. **Walk the page tree (`pages.go`)** — Follow `/Root` → `/Pages`, iteratively walk `/Kids` to
   count distinct leaf pages, verify the root `/Count` (refusing if missing, warning if it
   disagrees with the walk), and refuse malformed structural nodes (`/Page` with `/Kids`, non-array
   `/Kids`). Any counted damage (shifted xref, catalog fallback, `/Count` disagreement, cycles,
   non-dict or non-`/Page` kids, malformed `/ObjStm` headers) is recorded and printed on stderr
   (`main.go`) alongside exit `0`.

## Verification summary

`pagecount` is strict by default: full-file xref scanning remains retired, and all active
compatibility exceptions (warnings and silent syntax tolerances) are governed by
[`COMPATIBILITY.md`](COMPATIBILITY.md) (`docs/compat.go`) and checked by `TestCompatLedgerSync`.

- **Strict simplification (`af28760`):** Retiring the full-file xref scan/rebuild fallback
  (`rebuild`, `headerBefore`, `errXrefDamaged`) cut `internal/pdf` non-test NCLOC from
  `1,282 → 1,132` (−150 lines, −11.7%) and removed the deleted-object revival hazard.
- **Suite determinism (`replication/false-alarm.txt`):** `300` deliberate full-suite runs on
  unchanged code (plus `5` earlier clean baseline/CI runs, `N = 305`) produced `0` failures,
  bounding the suite's false-alarm rate at `f ≤ 0.98%` (one-sided 95%).
- **Held-out test set (`9c178d4`, 400 files, `replication/README.md`):** Post-fix re-evaluation
  after empty-password Standard decryption (`047af3c`) and bounded local xref/catalog recovery
  (`9c178d4`), not a new blind pre-registered run:
  - **Blind arbiter (390 scored files):** `390/390` (`100.0%`, 95% CI `99.0%–100.0%`), tying `gs`
    with `0` files where another tool beat `pagecount` (`390/397`, `98.2%`, 95% CI `96.4%–99.1%`
    including the 7 user-password `test123` files).
  - **Seven-tool vote (400 files):** `397/400` (`99.2%`, 95% CI `97.8%–99.7%`); `10/400` refusals
    (`2.5%`, 95% CI `1.4%–4.5%`): 9 refused by all eight tools plus `samples/2739771.pdf`
    (corrupted xref and two dangling kids, arbiter `unknown`).
  - **Archived pre-registered baseline (`fb0de40`, immutable):** `380/390` (`97.4%`, 95% CI
    `95.3%–98.6%`) against the arbiter (`380/397`, `95.7%`, 95% CI `93.2%–97.3%` with `test123`)
    and `388/400` (`97.0%`, 95% CI `94.8%–98.3%`) against the vote; all 10 arbiter misses were
    empty-password encrypted files.
- **Validation set (`a64b02a`, archived):** `200/200` RECAP court filings counted with `0`
  disagreements (`0%`, 95% CI `0%–1.9%`), `0` refusals, and `0` warnings; `45/45` (`100%`, 95% CI
  `92.1%–100%`) damaged cases matched the seven-tool policy vote.
- **Automated checks (`make check`):**
  ```sh
  go test -count=1 ./...
  go test -tags tools -c ./cmd/compare && rm -f compare.test
  go vet ./...
  ```
  Covers `TestNoNet`, `TestCompatLedgerSync` (`docs/`), `TestPerformanceCeiling` (`internal/pdf`),
  `TestPolicyVote` (`replication/`), and compile-gating the external-tool tests in
  `cmd/compare/tools_test.go` (run with `go test -tags tools ./cmd/compare` when all eight PDF tools
  are installed).

## Documentation

- [COMPATIBILITY.md](COMPATIBILITY.md) — Machine-checked ledger of active and retired compatibility
  rules, evidence status, and follow-up ablation plan.
- [replication/README.md](replication/README.md) — Full historical comparison tables (held-out test
  set, arbiter scores, validation set, refusals, planted faults, performance ceilings) and how to
  rerun comparisons.
- [internal/pdf/README.md](internal/pdf/README.md) — Parser types, data flow, and ISO 32000-1
  section index.
