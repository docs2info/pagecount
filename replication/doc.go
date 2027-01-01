// Copyright © 2026 Peter Williams. All rights reserved.

// Package replication holds the published comparison run: compare.tsv (every tool's result on every
// file), versions.txt (the version of each tool that produced it), tools.txt (the comparison set,
// one name per line), refusals.tsv (hand-made decisions on pagecount's refusals) and the summary of
// that run. Its tests check those files against each other and against the comparison set in code.
package replication
