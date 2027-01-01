// Copyright © 2026 Peter Williams. All rights reserved.

package compare

// stats.go holds the statistics every published rate and every "beats" claim rests on: the Wilson
// score interval for a proportion and the exact McNemar test for two tools scored on the same
// files.

import "math"

// z95 is the standard normal quantile for a two-sided 95% interval.
const z95 = 1.959963984540054

// Wilson returns the 95% Wilson score interval for k successes in n trials, as fractions in [0, 1].
// It returns 0, 1 when n is 0 or k is outside [0, n].
func Wilson(k, n int) (lo, hi float64) {
	if n <= 0 || k < 0 || k > n {
		return 0, 1
	}
	p, fn, z2 := float64(k)/float64(n), float64(n), z95*z95
	den := 1 + z2/fn
	mid := (p + z2/(2*fn)) / den
	half := z95 / den * math.Sqrt(p*(1-p)/fn+z2/(4*fn*fn))
	return max(0, mid-half), min(1, mid+half)
}

// McNemar returns the exact two-sided p-value of McNemar's test, where b files were scored right
// for the first tool only and c for the second only: twice the binomial(b+c, ½) tail at
// min(b, c), capped at 1. It returns 1 when b+c is 0 or either count is negative.
func McNemar(b, c int) float64 {
	n := b + c
	if n <= 0 || b < 0 || c < 0 {
		return 1
	}
	lgn, _ := math.Lgamma(float64(n + 1))
	tail := 0.0
	for k := 0; k <= min(b, c); k++ {
		lk, _ := math.Lgamma(float64(k + 1))
		lnk, _ := math.Lgamma(float64(n - k + 1))
		tail += math.Exp(lgn - lk - lnk - float64(n)*math.Ln2)
	}
	return min(1, 2*tail)
}
