#!/bin/sh
# Copyright © 2026 Peter Williams, 21 Boyle St, Ashburton 3147, Vic, Australia. All rights reserved.

# faults.sh plants, one at a time, the fault each README "Wrong if" check looks for, and shows that
# check failing. Source faults go through go test -overlay and data faults into a temporary copy,
# so the working tree is never written. Each check first runs unplanted and must pass.
#
#   replication/faults.sh
#
# Prints each fault, the check's verdict and the first lines of its failing output. Exit 0 when
# every check passes unplanted and fails with its fault; exit 1 when one does not; exit 2 when a
# tool is missing or a fault could not be planted.
set -u

for t in go sed grep awk mktemp; do
	command -v "$t" >/dev/null 2>&1 || {
		echo "faults: $t not on PATH" >&2
		exit 2
	}
done
repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo" || exit 2
work=$(mktemp -d) || exit 2
trap 'rm -rf "$work"' EXIT
bad=0

# plant FILE FROM TO writes FILE with the one line equal to FROM replaced by TO to $work/m.go and
# an overlay for it to $work/o.json.
plant() {
	n=$(grep -cxF -- "$2" "$1")
	if [ "$n" -ne 1 ]; then
		echo "faults: $1 has $n lines equal to '$2', want 1" >&2
		exit 2
	fi
	awk -v from="$2" -v to="$3" '$0 == from { print to; next } 1' "$1" >"$work/m.go"
	printf '{"Replace":{"%s":"%s"}}\n' "$repo/$1" "$work/m.go" >"$work/o.json"
}

# verdict NAME CLEAN_RC FAULT_RC OUT reports the check NAME: it must pass clean and fail planted.
verdict() {
	if [ "$2" -ne 0 ]; then
		echo "FAIL $1: fails with no fault planted"
		bad=1
	elif [ "$3" -eq 0 ]; then
		echo "FAIL $1: passes with the fault planted"
		bad=1
	else
		echo "ok   $1: passes clean, fails planted:"
		grep -m 3 -E 'got|want|differ|policy|FAIL:' "$4" | sed 's/^/       /'
	fi
}

echo "1. TestCountPages. Fault: every count one too high."
plant internal/pdf/pages.go '	return n, d.warnings, nil' '	return n + 1, d.warnings, nil'
go test -count=1 -run '^TestCountPages$' ./internal/pdf >"$work/clean" 2>&1
c=$?
go test -count=1 -overlay "$work/o.json" -run '^TestCountPages$' ./internal/pdf >"$work/out" 2>&1
verdict TestCountPages $c $? "$work/out"

echo "2. TestDamaged. Fault: a root /Pages with no /Count is counted, not refused (the tools' majority refuses)."
plant internal/pdf/pages.go '		return 0, errors.New("/Pages has no /Count")' '		return walked, nil'
go test -count=1 -run '^TestDamaged$' ./internal/pdf >"$work/clean" 2>&1
c=$?
go test -count=1 -overlay "$work/o.json" -run '^TestDamaged$' ./internal/pdf >"$work/out" 2>&1
verdict TestDamaged $c $? "$work/out"

# Data faults: compare.tsv with pagecount printing 3 on 41-count-missing, which the majority
# refuses, as fault 2 would make it.
mkdir "$work/rep" "$work/bad" || exit 2
for f in compare.tsv refusals.tsv versions.txt tools.txt; do
	cp "replication/$f" "$work/rep/$f" && cp "replication/$f" "$work/bad/$f" || exit 2
done
awk -F'\t' -v OFS='\t' '$1 == "damaged/41-count-missing.pdf" && $3 == "pagecount" && $5 == "REFUSED" { $5 = 3; n++ } 1
	END { exit n != 1 }' replication/compare.tsv >"$work/bad/compare.tsv" || {
	echo "faults: no REFUSED pagecount row for damaged/41-count-missing.pdf in compare.tsv" >&2
	exit 2
}
go test -c -o "$work/rep.test" ./replication || exit 2
go build -o "$work/summary" ./cmd/summary || exit 2

echo "3. TestPolicyVote. Fault: pagecount prints 3 where the majority refuses (compare.tsv)."
(cd "$work/rep" && "$work/rep.test" -test.run '^TestPolicyVote$') >"$work/clean" 2>&1
c=$?
(cd "$work/bad" && "$work/rep.test" -test.run '^TestPolicyVote$') >"$work/out" 2>&1
verdict TestPolicyVote $c $? "$work/out"

echo "4. summary -refusals, section 4. Fault: the same compare.tsv."
"$work/summary" -refusals "$work/rep/refusals.tsv" "$work/rep/compare.tsv" | grep -q ' 0 differ$'
c=$?
"$work/summary" -refusals "$work/bad/refusals.tsv" "$work/bad/compare.tsv" >"$work/out" 2>&1
grep -q ' 0 differ$' "$work/out"
f=$?
[ "$f" -ne 0 ] && f=1 || f=0
grep -A1 '^4\.' "$work/out" >"$work/sec4"
verdict 'summary section 4' $c $f "$work/sec4"

exit $bad
