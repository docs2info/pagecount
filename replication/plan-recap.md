# Plan addendum: a random sample of the RECAP archive

Written 2026-11-22, before any file of this sample is drawn, downloaded or run. It adds to
`plan.md` and does not change it. The test set in `plan.md` (400 files from `~/data/corpus`
`samples/` and `testdata/`) is not a sample of any population, so its results stay validation
for the claim below.

## Population

Documents in the RECAP archive: the PDFs CourtListener holds for U.S. federal court filings.
RECAP holds only filings that some PACER user bought and uploaded, so this is not all federal
filings, and nothing here predicts for filings outside the archive.

## Sampling frame

CourtListener RECAP documents that are available to download: a `recap-documents` record with
`is_available` true and a `filepath_local` ending in `.pdf`, fetched from
`https://storage.courtlistener.com/<filepath_local>`.

## Draw

- **Method:** uniform over the archive by document ID. Before the draw, the largest RECAP
  document ID is read from the API and recorded as `max_id`. IDs are then drawn uniformly at
  random from 1 to `max_id`, without replacement. Each available document has exactly one ID, so
  every one has the same chance of being drawn.
- **Randomness:** Go `math/rand/v2` PCG, seeded from the SHA-256 of the string
  `pagecount-recap-2026-11-22`.
- **Rejection:** a drawn ID is rejected, with its reason recorded, when no document has it; when
  `is_available` is false; when `filepath_local` is empty or does not end in `.pdf`; when the
  download fails after 3 tries; when the bytes do not start with `%PDF`; or when the document or
  its SHA-256 is one of the 200 validation files in `files.csv`. Nothing else is rejected: no
  court, date, page count or size filter.
- **Record:** every drawn ID, in order, with "kept" or its rejection reason; `max_id`; the seed;
  and the rejection count by reason. Committed with the sample.
- **Stop:** when 1,000 documents are kept.

## Data handling

RECAP files hold personal data. The files go to `~/data/corpus/recap-sample/` and are never
committed. The repo commits only, per file, the SHA-256, the CourtListener document ID and the
URL (as `files.csv` does).

## Ground truth

Page counts from a blind arbiter: the go3-pdfium Claude session, as for `arbiter-counts.tsv`. It
is given only a list of SHA-256 and local path, sees none of the eight tools' output, and uses
none of them. Its counts are committed, with its commit and the file's SHA-256, before any tool
is scored. Files it leaves unknown are listed and not scored, and their share is reported. The
arbiter is a Claude session, not a person; S3 is met only on that stated basis.

## Metric

A file fails when a tool's result differs from the arbiter's count; a refusal of a counted file
is a failure. For each of the eight tools: failures out of the counted files, with the 95% Wilson
interval and the one-sided 95% upper bound on the failure rate (Clopper-Pearson). For each other
tool T, pagecount and T are paired on the counted files, and McNemar's exact test gives p; one
"beats" the other only when p < 0.05.

Kinds of file, each with its share of the sample (Wilson interval, an estimate of its share in
the archive) and pagecount's failures within it (with the one-sided 95% upper bound):

- encrypted: the trailer has `/Encrypt`;
- image only: no page uses a font (`pdffonts` lists none);
- large: 500 pages or more by the arbiter's count, or 50 MB or more.

## Sample size

1,000 kept documents. With 0 failures the one-sided 95% upper bound is 0.30%; with 3 it is
0.77%.

## Result that would refute the claim

The claim: on documents in the RECAP archive, pagecount's failure rate against the arbiter is
below 1%, and no other tool beats it. It is refuted if either holds:

1. the one-sided 95% lower bound on pagecount's failure rate is above 1%;
2. some tool T beats pagecount: McNemar p < 0.05 with more files where only T is right.

It is supported if neither holds and the one-sided 95% upper bound is below 1%. Otherwise the
result is inconclusive at this sample size, and the README says so.

## Tools

The eight in `tools.txt`, at the versions `compare` records for the run. pagecount is built from
the commit the run names, and its parser is not changed between this plan's commit and the run.
