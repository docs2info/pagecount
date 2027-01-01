# replication

## Held-out test set (`9c178d4`, 400 files)

Against the blind arbiter (`390` scored files; `+7` user-password `test123` files = `397`) and
the seven-tool vote (`397/400`, `99.2%`, 95% CI `97.8%–99.7%`; baselines: always refuse `10/400`
[`2.5%`], always 1 page `56/400` [`14.0%`]):

| Tool      | Arbiter | Rate (95% CI)         | +`test123` | Rate (95% CI)       | Vote (390) | Rate (95% CI)       |
|-----------|--------:|-----------------------|-----------:|---------------------|-----------:|---------------------|
| pagecount | 390/390 | 100.0% (99.0%–100.0%) |    390/397 | 98.2% (96.4%–99.1%) |    388/390 | 99.5% (98.1%–99.9%) |
| gs        | 390/390 | 100.0% (99.0%–100.0%) |    390/397 | 98.2% (96.4%–99.1%) |    388/390 | 99.5% (98.1%–99.9%) |
| qpdf      | 389/390 | 99.7% (98.6%–100.0%)  |    389/397 | 98.0% (96.1%–99.0%) |    388/390 | 99.5% (98.1%–99.9%) |
| pdfinfo   | 388/390 | 99.5% (98.1%–99.9%)   |    388/397 | 97.7% (95.7%–98.8%) |    388/390 | 99.5% (98.1%–99.9%) |
| pdf.js    | 388/390 | 99.5% (98.1%–99.9%)   |    388/397 | 97.7% (95.7%–98.8%) |    387/390 | 99.2% (97.8%–99.7%) |
| mutool    | 387/390 | 99.2% (97.8%–99.7%)   |    387/397 | 97.5% (95.4%–98.6%) |    387/390 | 99.2% (97.8%–99.7%) |
| pdfium    | 387/390 | 99.2% (97.8%–99.7%)   |    387/397 | 97.5% (95.4%–98.6%) |    387/390 | 99.2% (97.8%–99.7%) |
| pdfcpu    | 383/390 | 98.2% (96.3%–99.1%)   |    383/397 | 96.5% (94.2%–97.9%) |    384/390 | 98.5% (96.7%–99.3%) |

Remaining refusal (`10/400`; `9` refused by all eight tools): `samples/2739771.pdf`
(`75bd0033a2ddbb69`, arbiter `unknown`, vote `149` — corrupted xref and two dangling kids).

## Compatibility

`pagecount` is strict by default and refuses unreadable or malformed PDFs (exit `2`).
Ledgered exceptions emit stderr warnings ([`COMPATIBILITY.md`](../COMPATIBILITY.md)).

## Files and scripts

| File | Role |
|------|------|
| `test.tsv`, `arbiter-counts.tsv` | 400 held-out SHA-256s and blind arbiter counts (`TestArbiterCounts`) |
| `test-compare*.tsv`, `test-*.txt` | Held-out eight-tool runs, summary, tool versions, and run-to-run spread |
| `files.csv`, `corpus.txt`, `tools.txt` | Validation manifest, fixture hashes, and tool list (`TestToolsTxt`) |
| `compare.tsv`, `refusals.tsv`, `versions.txt` | Validation run checked by `TestReplicationComplete` and `TestPolicyVote` |
| `summary.txt`, `plan.md`, `false-alarm.txt` | Validation summary, held-out plan, and 300-run determinism log (`f ≤ 0.98%`) |
| `*.sh` | Draw (`draw-test.sh`), runners (`run-test.sh`, `run.sh`), `producers.sh`, `faults.sh` |

## Rerun

```sh
cd replication && npm install # installs pdf.js into replication/node_modules
CORPUS_DIR=~/data/corpus replication/draw-test.sh
CORPUS_DIR=~/data/corpus replication/run-test.sh
RECAP_DIR=DIR replication/run.sh
replication/faults.sh
```
