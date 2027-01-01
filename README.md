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
3. **Load cross-references (`xref.go`)** — Locate `startxref` in the final 1024 bytes, follow
   `/Prev` across classic tables, xref streams, and hybrid `/XRefStm`, and resolve objects strictly
   by offset, number, and generation. Encrypted files and unreadable or mismatched xrefs are refused
   cleanly rather than scanned.
4. **Walk the page tree (`pages.go`)** — Follow `/Root` → `/Pages`, iteratively walk `/Kids` to
   count distinct leaf pages, verify the root `/Count` (refusing if missing, warning if it disagrees
   with the walk), and refuse malformed nodes (`/Page` with `/Kids`, non-array `/Kids`).

## Verification summary

`pagecount` is strict by default: unreadable or mismatched cross-reference tables are refused
cleanly rather than rebuilt by scanning, reducing parser complexity with zero loss on real
non-synthetic documents:

- **Strict simplification:** Retiring the xref scan/rebuild fallback (`rebuild`, `headerBefore`,
  `errXrefDamaged`) cut `internal/pdf` non-test NCLOC from `1,282 → 1,132` (−150 lines, −11.7%) and
  removed the deleted-object revival hazard.
- **Suite determinism (`replication/false-alarm.txt`):** `300` deliberate full-suite runs on
  unchanged code (plus `5` earlier clean baseline/CI runs, `N = 305`) produced `0` failures,
  bounding the suite's false-alarm rate at `f ≤ 0.98%` (one-sided 95%).
- **Archived corpus & blind arbiter snapshots (pre-strict baseline, immutable):**
  - **200 RECAP filings:** `200 / 200` counted with `0` disagreements and `0` warnings; `0 / 200`
    triggered xref rebuild.
  - **400 held-out files (390 arbiter-counted, 10 encrypted):** `380 / 380` non-encrypted files
    across 37 producers matched the blind arbiter (`0 / 380` miscounts; `≤7.8%` per-producer 95%
    upper bound); retiring xref scan/rebuild affected `0 / 380` real scored documents (only 3
    malformed `testdata/` fixtures and 1 unscored `samples/` file with dangling kids).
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
