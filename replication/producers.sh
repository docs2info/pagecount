#!/bin/sh
# Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

# producers.sh counts the producer families of the held-out test files that the arbiter counted
# and pagecount did not refuse, so the per-file bound on pagecount's failure rate can be restated
# per producer. Files from one producer tend to pass or fail together, so the producer is the
# fairer independent unit.
#
#   CORPUS_DIR=~/data/corpus replication/producers.sh > replication/producers.txt
#
# A file is in the set when arbiter-counts.tsv gives it a page count and test-compare.tsv gives
# pagecount a page count for it. Its producer is pdfinfo's Producer field; family() reduces that
# to a family (rule below). Prints each family with its file count, then P and 1 − 0.05^(1/P).
# Only family names and counts are printed: the corpus is private and no path or file content is
# published. Exit 2 when a tool, input or corpus file is missing.
#
# Family rule: drop any "; modified using …" suffix, keeping the producer that wrote the file; then
# the first matching pattern in family() names the family, merging versions, platforms and vendor
# builds of one engine (GPL/AFPL/Aladdin/ESP Ghostscript; pdfTeX with MiKTeX; Word of every
# release; Quartz on Mac OS X and macOS; iText with iTextSharp). An unmatched producer is its own
# family, named by its text before the first version number. Files with no Producer form one
# family, which can only lower P.
set -eu
# A missing corpus file must fail the run from inside the read loop.
set -o pipefail

for t in pdfinfo awk sort; do
	command -v "$t" >/dev/null 2>&1 || {
		echo "producers: $t not on PATH" >&2
		exit 2
	}
done
: "${CORPUS_DIR:?set CORPUS_DIR to the corpus git repo draw-test.sh read}"
rep=$(cd "$(dirname "$0")" && pwd)
for f in arbiter-counts.tsv test-compare.tsv test-paths.tsv; do
	[ -r "$rep/$f" ] || {
		echo "producers: $rep/$f not found" >&2
		exit 2
	}
done

awk -F'\t' '
	FILENAME ~ /arbiter-counts/ { if (FNR > 1 && $2 ~ /^[0-9]+$/) arb[$1] = 1; next }
	FILENAME ~ /test-compare/ {
		if ($3 == "pagecount" && $5 ~ /^[0-9]+$/) { s = $2; if (s in arb) pc[s] = 1 }
		next
	}
	$1 in pc { print $2 }' \
	"$rep/arbiter-counts.tsv" "$rep/test-compare.tsv" "$rep/test-paths.tsv" |
	while IFS= read -r path; do
		[ -r "$CORPUS_DIR/$path" ] || {
			echo "producers: a test file is missing from CORPUS_DIR" >&2
			exit 2
		}
		{ pdfinfo "$CORPUS_DIR/$path" 2>/dev/null || true; } | awk '/^Producer:/ { sub(/^Producer: */, ""); p = $0 } END { print p }'
	done |
	awk '
	function family(p, l) {
		sub(/; modified using.*/, "", p)
		l = tolower(p)
		if (l == "") return "none"
		if (l ~ /pdftex/) return "pdfTeX"
		if (l ~ /ghostscript/) return "Ghostscript"
		if (l ~ /quartz pdfcontext/) return "Apple Quartz"
		if (l ~ /^skia\/pdf/) return "Skia"
		if (l ~ /^microsoft.* word/) return "Microsoft Word"
		if (l ~ /^microsoft.* excel/) return "Microsoft Excel"
		if (l ~ /^microsoft.* powerpoint/) return "Microsoft PowerPoint"
		if (l ~ /^microsoft: print to pdf/) return "Microsoft Print to PDF"
		if (l ~ /^adobe pdf library/) return "Adobe PDF Library"
		if (l ~ /^acrobat distiller/) return "Acrobat Distiller"
		if (l ~ /^acrobat pdfwriter/) return "Acrobat PDFWriter"
		if (l ~ /^adobe acrobat/) return "Adobe Acrobat"
		if (l ~ /^itext/) return "iText"
		if (l ~ /ilovepdf/) return "iLovePDF"
		if (l ~ /^libreoffice/) return "LibreOffice"
		if (l ~ /^pdflib plop/) return "PDFlib PLOP"
		if (l ~ /^3-heights/) return "3-Heights"
		if (l ~ /^nuance pdf create/) return "Nuance PDF Create"
		if (l ~ /^quarkxpress/) return "QuarkXPress"
		sub(/[ ,;(]+([vV]?[0-9]|[Vv]ersion|for |\().*/, "", p)
		return p
	}
	{ n[family($0)]++; files++ }
	END {
		cmd = "sort -k1,1nr -k2"
		if (files == 0) exit 2
		for (f in n) { printf "%d\t%s\n", n[f], f | cmd; P++ }
		close(cmd)
		printf "files\t%d\nP\t%d\nbound\t%.2f%%\n", files, P, 100 * (1 - 0.05 ^ (1 / P))
	}'
