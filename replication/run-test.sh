#!/bin/sh
# Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

# run-test.sh runs the eight tools on the held-out test set twice and writes, in replication/:
# test-compare.tsv and test-compare-2.tsv (one per run), test-summary.txt (cmd/summary on run 1),
# test-versions.txt, and test-spread.txt (per tool, the files whose result differs between runs).
#
#   CORPUS_DIR=~/data/corpus replication/run-test.sh
#
# Files are read from CORPUS_DIR at the paths in test-paths.tsv (written by draw-test.sh) and
# checked against the SHA-256 values in test.tsv before the run; in the results each file is named
# test/SHA256.pdf, so no corpus path is published. pagecount is built from HEAD, not the working
# tree. Every comparison tool must be installed, or compare fails and names the missing ones.
set -eu

: "${CORPUS_DIR:?set CORPUS_DIR to the corpus git repo draw-test.sh read}"
repo=$(cd "$(dirname "$0")/.." && pwd)
rep=$repo/replication
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for f in test.tsv test-paths.tsv; do
	[ -r "$rep/$f" ] || {
		echo "run-test: $rep/$f not found; run draw-test.sh" >&2
		exit 2
	}
done
cut -f1 "$rep/test-paths.tsv" >"$work/want"
if ! tail -n +2 "$rep/test.tsv" | cmp -s - "$work/want"; then
	echo "run-test: test-paths.tsv does not list the files in test.tsv; run draw-test.sh" >&2
	exit 2
fi

mkdir "$work/src" "$work/test"
git -C "$repo" archive HEAD | tar -x -C "$work/src"
rev=$(git -C "$repo" rev-parse HEAD)
(cd "$work/src" && CGO_ENABLED=0 go build -trimpath -o "$work/bin/pagecount" .)
(cd "$repo" && go build -o "$work/bin/compare" ./cmd/compare && go build -o "$work/bin/summary" ./cmd/summary)
ln -s "$rep" "$work/replication"

while IFS="$(printf '\t')" read -r sum path; do
	got=$(shasum -a 256 <"$CORPUS_DIR/$path" | cut -d' ' -f1)
	if [ "$got" != "$sum" ]; then
		echo "run-test: $path: SHA-256 $got, test.tsv says $sum" >&2
		exit 1
	fi
	ln -s "$CORPUS_DIR/$path" "$work/test/$sum.pdf"
	echo "test/$sum.pdf"
done <"$rep/test-paths.tsv" >"$work/files.txt"

for run in 1 2; do
	out=$rep/test-compare.tsv
	[ "$run" = 2 ] && out=$rep/test-compare-2.tsv
	echo "run-test: run $run" >&2
	(cd "$work" && bin/compare -pagecount bin/pagecount -pagecount-version "$rev" \
		-o "$out" -versions "$rep/test-versions.txt" files.txt)
done
"$work/bin/summary" "$rep/test-compare.tsv" |
	awk -v date="$(date +%F)" 'NR == 1 { print; print "run\t" date; next } 1' >"$rep/test-summary.txt"

# Spread: per tool, files whose result differs between the two runs.
awk -F'\t' 'FNR == 1 { f++; next }
	f == 1 { a[$1 "\t" $3] = $5; tools[$3] = 1; next }
	{ if (a[$1 "\t" $3] != $5) d[$3]++ }
	END { for (t in tools) printf "%s\t%d\n", t, d[t] + 0 }' \
	"$rep/test-compare.tsv" "$rep/test-compare-2.tsv" | sort >"$rep/test-spread.txt"
echo "run-test: wrote test-compare.tsv, test-compare-2.tsv, test-summary.txt, test-versions.txt, test-spread.txt" >&2
