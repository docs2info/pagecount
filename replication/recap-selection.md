# How the 200 RECAP files were selected

Run on 2026-10-25 against CourtListener's public RECAP search API, without an API key.

## Query

`GET https://www.courtlistener.com/api/rest/v4/search/` with:

| Parameter        | Value                       |
|------------------|-----------------------------|
| `type`           | `rd` (RECAP documents)      |
| `q`              | `description:redacted`      |
| `available_only` | `on`                        |
| `court`          | `nysd cacd ilnd txsd dcd`   |
| `order_by`       | `entry_date_filed desc`     |

The courts are S.D.N.Y., C.D. Cal., N.D. Ill., S.D. Tex. and D.D.C. The search was paged with each
response's `next` link until 200 documents had been kept.

## Exclusions

Results were taken in order. A result was skipped if:

- its `filepath_local` does not end in `.pdf`;
- its `page_count` is missing, 0 or more than 60;
- the download from `https://storage.courtlistener.com/<filepath_local>` failed;
- the downloaded bytes do not start with `%PDF`.

The number of results skipped was not recorded.

## Result

200 documents: S.D.N.Y. 106, D.D.C. 43, C.D. Cal. 32, N.D. Ill. 19; S.D. Tex. returned none.
Largest 55 pages, 1,622 pages in all, 186 distinct SHA-256 values. Each file's URL and SHA-256 is
in `files.csv`. Our observation: the run's manifest (id, court, URL, SHA-256, page count) has the
same 200 ids and SHA-256 values.
