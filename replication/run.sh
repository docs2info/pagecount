#!/bin/sh
# Rebuilds versions.txt, compare.tsv and summary.txt in replication/ from scratch, and copies
# compare.tsv and summary.txt to history/compare-DATE.tsv and history/summary-DATE.txt.
#
#   RECAP_DIR=DIR replication/run.sh
#
# RECAP_DIR holds the 200 RECAP PDFs named in files.csv; each row's url is its CourtListener
# source. pagecount and the damaged files are built from HEAD (not the working tree) in a
# temporary directory; every file is checked against its SHA-256 in files.csv before the run.
# Every comparison tool must be installed, or compare fails and names the missing ones; pdf.js comes
# from replication/node_modules (cd replication && npm install).
# Results cite the commit they were built from, so they are committed in their own commit after that
# commit; never amend results into a code commit.
set -eu

: "${RECAP_DIR:?set RECAP_DIR to the directory holding the RECAP PDFs listed in files.csv}"
if [ ! -d "$RECAP_DIR" ]; then
	echo "RECAP_DIR=$RECAP_DIR is not a directory" >&2
	exit 1
fi
repo=$(cd "$(dirname "$0")/.." && pwd)
rep=$repo/replication
date=${DATE:-$(date +%F)}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir "$work/src"
git -C "$repo" archive HEAD | tar -x -C "$work/src"
rev=$(git -C "$repo" rev-parse HEAD)
(
	cd "$work/src"
	CGO_ENABLED=0 go build -trimpath -o "$work/bin/pagecount" .
	go test -count=1 -run TestDamaged ./internal/pdf -update >&2
)
(
	cd "$repo"
	go build -o "$work/bin/compare" ./cmd/compare
	go build -o "$work/bin/summary" ./cmd/summary
)

ln -s "$(cd "$RECAP_DIR" && pwd)" "$work/recap"
ln -s "$rep" "$work/replication"
ln -s "$work/src/internal/pdf/testdata/damaged" "$work/damaged"
if command -v sha256sum >/dev/null 2>&1; then sha=sha256sum; else sha='shasum -a 256'; fi
tail -n +2 "$rep/files.csv" | cut -d, -f1,2 | awk -F, '{print $2 "  " $1}' >"$work/sums"
tail -n +2 "$rep/files.csv" | cut -d, -f1 >"$work/files.txt"
(cd "$work" && $sha -c --quiet sums)

(cd "$repo" && go test -count=1 -run TestReferenceTools -v ./cmd/compare >&2)
(
	cd "$work"
	bin/compare -pagecount bin/pagecount -pagecount-version "$rev" \
		-o "$rep/compare.tsv" -versions "$rep/versions.txt" files.txt
)
"$work/bin/summary" -refusals "$rep/refusals.tsv" "$rep/compare.tsv" |
	awk -v date="$date" 'NR == 1 { print; print "run\t" date; next } 1' >"$rep/summary.txt"
mkdir -p "$rep/history"
cp "$rep/compare.tsv" "$rep/history/compare-$date.tsv"
cp "$rep/summary.txt" "$rep/history/summary-$date.txt"
echo "wrote $rep/compare.tsv, $rep/summary.txt, $rep/versions.txt; copied to $rep/history/" >&2
