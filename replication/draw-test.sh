#!/bin/sh
# Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

# draw-test.sh draws the held-out test set from the PDF corpus git repo in CORPUS_DIR. It writes
# replication/test.tsv, one SHA-256 per file under the header "sha256" (no paths: some corpus file
# names may be personal), and replication/test-paths.tsv (gitignored), "sha256<TAB>path" rows
# that say where each file is in CORPUS_DIR.
#
#   CORPUS_DIR=~/data/corpus replication/draw-test.sh
#
# The pool is every *.pdf committed at CORPUS_DIR's HEAD under samples/ or testdata/, except
# samples/core/ (fixtures other repos' tests depend on). A pool file whose working copy differs
# from HEAD is an error. Files whose SHA-256 equals that of a file in files.csv, corpus.txt or
# compare.tsv (the validation files) are dropped, and of files with equal bytes only the first path
# in byte order is kept. Each remaining file's key is the SHA-256 of SEED followed by its own
# SHA-256 in hex; the N files with the lowest keys are the test set, listed by SHA-256. Only names
# and bytes are read: no PDF is parsed.
set -eu

SEED=${SEED:-pagecount-test-2026-11-21}
N=${N:-400}
: "${CORPUS_DIR:?set CORPUS_DIR to the corpus git repo (holds samples/ and testdata/)}"
for t in git shasum awk sort; do
	command -v "$t" >/dev/null 2>&1 || {
		echo "draw-test: $t not on PATH" >&2
		exit 2
	}
done
rep=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
tab=$(printf '\t')

# Validation SHA-256 values: column 2 of files.csv and compare.tsv, the last field of corpus.txt.
{
	tail -n +2 "$rep/files.csv" | cut -d, -f2
	tail -n +2 "$rep/compare.tsv" | cut -f2
	awk '{ print $NF }' "$rep/corpus.txt"
} | sort -u >"$work/validation"

cd "$CORPUS_DIR"
git ls-tree -r --name-only -z HEAD -- samples testdata | tr '\0' '\n' |
	awk '/\.pdf$/ && !/^samples\/core\// && !/\t/' | LC_ALL=C sort >"$work/pool"
git diff --name-only HEAD -- samples testdata | LC_ALL=C sort >"$work/changed"
if LC_ALL=C comm -12 "$work/pool" "$work/changed" | grep -q .; then
	echo "draw-test: pool files differ from HEAD in $CORPUS_DIR:" >&2
	LC_ALL=C comm -12 "$work/pool" "$work/changed" >&2
	exit 2
fi
while IFS= read -r p; do
	s=$(shasum -a 256 <"$p" | cut -d' ' -f1)
	k=$(printf '%s%s' "$SEED" "$s" | shasum -a 256 | cut -d' ' -f1)
	printf '%s\t%s\t%s\n' "$k" "$s" "$p"
done <"$work/pool" >"$work/keyed"

awk -F'\t' 'NR == FNR { v[$1] = 1; next } !($2 in v) && !seen[$2]++' \
	"$work/validation" "$work/keyed" | LC_ALL=C sort -t"$tab" -k1,1 >"$work/eligible"
have=$(wc -l <"$work/eligible" | tr -d ' ')
if [ "$have" -lt "$N" ]; then
	echo "draw-test: $have eligible files, want $N" >&2
	exit 2
fi
head -n "$N" "$work/eligible" | awk -F'\t' '{ print $2 "\t" $3 }' | LC_ALL=C sort >"$work/drawn"
{
	echo sha256
	cut -f1 "$work/drawn"
} >"$rep/test.tsv"
cp "$work/drawn" "$rep/test-paths.tsv"
echo "draw-test: corpus $(git rev-parse HEAD), pool $(wc -l <"$work/pool" | tr -d ' '), eligible $have, drew $N" >&2
