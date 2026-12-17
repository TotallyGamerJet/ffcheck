// Package stats computes the evaluation statistics.
package stats

import (
	"math"
	"math/rand/v2"
	"slices"
	"sort"

	"github.com/TotallyGamerJet/ffcheck/ffeval/run"
)

// Metrics counts outcomes for one tool.
type Metrics struct {
	TP, FP, FN, TN int
}

// Count adds one outcome.
func (m *Metrics) Count(o run.Outcome) {
	switch o {
	case run.TP:
		m.TP++
	case run.FP:
		m.FP++
	case run.FN:
		m.FN++
	case run.TN:
		m.TN++
	}
}

// Precision is TP/(TP+FP), or NaN when the tool flags nothing.
func (m Metrics) Precision() float64 { return ratio(m.TP, m.TP+m.FP) }

// Recall is TP/(TP+FN).
func (m Metrics) Recall() float64 { return ratio(m.TP, m.TP+m.FN) }

// F1 is the harmonic mean of precision and recall, 2TP/(2TP+FP+FN).
func (m Metrics) F1() float64 { return ratio(2*m.TP, 2*m.TP+m.FP+m.FN) }

func ratio(a, b int) float64 {
	if b == 0 {
		return math.NaN()
	}
	return float64(a) / float64(b)
}

// Wilson returns the Wilson score interval for k successes in n trials.
func Wilson(k, n int, z float64) (lo, hi float64) {
	if n == 0 {
		return math.NaN(), math.NaN()
	}
	p := float64(k) / float64(n)
	nn := float64(n)
	den := 1 + z*z/nn
	center := (p + z*z/(2*nn)) / den
	half := z * math.Sqrt(p*(1-p)/nn+z*z/(4*nn*nn)) / den
	return math.Max(0, center-half), math.Min(1, center+half)
}

// BootstrapF1 returns a percentile interval for F1, skipping undefined resamples.
func BootstrapF1(outcomes []run.Outcome, b int, seed uint64, level float64) (lo, hi float64) {
	rng := rand.New(rand.NewPCG(seed, 3))
	vals := make([]float64, 0, b)
	n := len(outcomes)
	for range b {
		var m Metrics
		for range n {
			m.Count(outcomes[rng.IntN(n)])
		}
		if f := m.F1(); !math.IsNaN(f) {
			vals = append(vals, f)
		}
	}
	if len(vals) == 0 {
		return math.NaN(), math.NaN()
	}
	sort.Float64s(vals)
	a := (1 - level) / 2
	return quantile(vals, a), quantile(vals, 1-a)
}

func quantile(xs []float64, q float64) float64 {
	pos := q * float64(len(xs)-1)
	i := int(math.Floor(pos))
	if i >= len(xs)-1 {
		return xs[len(xs)-1]
	}
	return xs[i] + (pos-float64(i))*(xs[i+1]-xs[i])
}

// PairedTest compares ffcheck with one baseline on the same programs.
type PairedTest struct {
	Tool, Baseline string
	B              int // programs ffcheck labeled correctly and the baseline did not
	C              int // programs the baseline labeled correctly and ffcheck did not
}

// Pair builds the test from per-program outcomes in the same order.
func Pair(tool, baseline string, a, b []run.Outcome) PairedTest {
	t := PairedTest{Tool: tool, Baseline: baseline}
	for i := range a {
		switch {
		case a[i].Correct() && !b[i].Correct():
			t.B++
		case !a[i].Correct() && b[i].Correct():
			t.C++
		}
	}
	return t
}

// ExactMcNemarP is the two-sided exact (binomial) McNemar p-value.
func (t PairedTest) ExactMcNemarP() float64 { return ExactMcNemar(t.B, t.C) }

// ExactMcNemar returns min(1, 2·P(X ≤ min(b,c))) for X ~ Binomial(b+c, 1/2).
func ExactMcNemar(b, c int) float64 {
	n := b + c
	if n == 0 {
		return 1
	}
	k := min(b, c)
	var tail float64
	for i := 0; i <= k; i++ {
		tail += math.Exp(lchoose(n, i) - float64(n)*math.Ln2)
	}
	return math.Min(1, 2*tail)
}

func lchoose(n, k int) float64 {
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(k + 1))
	c, _ := math.Lgamma(float64(n - k + 1))
	return a - b - c
}

// Holm returns Holm's step-down adjusted p-values in the input order.
func Holm(ps []float64) []float64 {
	m := len(ps)
	idx := make([]int, m)
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return ps[idx[a]] < ps[idx[b]] })
	out := make([]float64, m)
	running := 0.0
	for rank, i := range idx {
		adj := math.Min(1, float64(m-rank)*ps[i])
		running = math.Max(running, adj)
		out[i] = running
	}
	return out
}

// CorpusPrecision bounds precision on the corpus, where recall is unknown.
type CorpusPrecision struct {
	Confirmed, Unconfirmed, Refuted int
}

// Total is the number of labeled findings.
func (c CorpusPrecision) Total() int { return c.Confirmed + c.Unconfirmed + c.Refuted }

// Lower counts only Confirmed findings as true positives.
func (c CorpusPrecision) Lower() float64 { return ratio(c.Confirmed, c.Total()) }

// Upper also counts Unconfirmed findings as true positives.
func (c CorpusPrecision) Upper() float64 { return ratio(c.Confirmed+c.Unconfirmed, c.Total()) }

// A12 is Vargha and Delaney's A, with ties counted as one half.
func A12(x, y []float64) float64 {
	if len(x) == 0 || len(y) == 0 {
		return math.NaN()
	}
	var gt, eq float64
	for _, a := range x {
		for _, b := range y {
			switch {
			case a > b:
				gt++
			case a == b:
				eq++
			}
		}
	}
	return (gt + eq/2) / float64(len(x)*len(y))
}

// Spearman returns Spearman's rho with average ranks for ties.
func Spearman(x, y []float64) float64 {
	rx, ry := ranks(x), ranks(y)
	return pearson(rx, ry)
}

func ranks(xs []float64) []float64 {
	idx := make([]int, len(xs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return xs[idx[a]] < xs[idx[b]] })
	r := make([]float64, len(xs))
	for i := 0; i < len(idx); {
		j := i
		for j+1 < len(idx) && xs[idx[j+1]] == xs[idx[i]] {
			j++
		}
		avg := float64(i+j)/2 + 1
		for k := i; k <= j; k++ {
			r[idx[k]] = avg
		}
		i = j + 1
	}
	return r
}

func pearson(x, y []float64) float64 {
	n := float64(len(x))
	var mx, my float64
	for i := range x {
		mx += x[i]
		my += y[i]
	}
	mx, my = mx/n, my/n
	var sxy, sxx, syy float64
	for i := range x {
		sxy += (x[i] - mx) * (y[i] - my)
		sxx += (x[i] - mx) * (x[i] - mx)
		syy += (y[i] - my) * (y[i] - my)
	}
	if sxx == 0 || syy == 0 {
		return 0
	}
	return sxy / math.Sqrt(sxx*syy)
}

// SpearmanCritical10 is the two-sided .05 critical rho for n = 10.
const SpearmanCritical10 = 0.648

// Drifts reports whether ten per-round values trend with the round number.
func Drifts(perRound []float64) bool {
	if len(perRound) != 10 {
		return false
	}
	order := make([]float64, len(perRound))
	for i := range order {
		order[i] = float64(i + 1)
	}
	return math.Abs(Spearman(order, perRound)) >= SpearmanCritical10
}

// Median returns the median of xs.
func Median(xs []float64) float64 {
	s := slices.Clone(xs)
	sort.Float64s(s)
	n := len(s)
	if n == 0 {
		return math.NaN()
	}
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// MannWhitney returns the two-sided Mann-Whitney U p-value: exact without
// ties, otherwise the normal approximation with corrections.
func MannWhitney(x, y []float64) float64 {
	n, m := len(x), len(y)
	if n == 0 || m == 0 {
		return math.NaN()
	}
	all := append(slices.Clone(x), y...)
	r := ranks(all)
	var rx float64
	for i := range n {
		rx += r[i]
	}
	u := rx - float64(n*(n+1))/2
	ties := tieTerm(all)
	if ties == 0 {
		return exactU(n, m, u)
	}
	N := float64(n + m)
	mu := float64(n*m) / 2
	sigma2 := float64(n*m) / 12 * ((N + 1) - ties/(N*(N-1)))
	if sigma2 <= 0 {
		return 1
	}
	z := (math.Abs(u-mu) - 0.5) / math.Sqrt(sigma2)
	if z < 0 {
		z = 0
	}
	return math.Min(1, math.Erfc(z/math.Sqrt2))
}

func tieTerm(xs []float64) float64 {
	s := slices.Clone(xs)
	sort.Float64s(s)
	var sum float64
	for i := 0; i < len(s); {
		j := i
		for j+1 < len(s) && s[j+1] == s[i] {
			j++
		}
		t := float64(j - i + 1)
		sum += t*t*t - t
		i = j + 1
	}
	return sum
}

func exactU(n, m int, u float64) float64 {
	// counts[k] is the number of rank arrangements with U = k.
	counts := uCounts(n, m)
	var total, le, ge float64
	for k, c := range counts {
		total += c
		if float64(k) <= u {
			le += c
		}
		if float64(k) >= u {
			ge += c
		}
	}
	return math.Min(1, 2*math.Min(le, ge)/total)
}

func uCounts(n, m int) []float64 {
	// f[i][j] holds the distribution of U for sizes i and j.
	f := make([][][]float64, n+1)
	for i := range f {
		f[i] = make([][]float64, m+1)
	}
	for i := 0; i <= n; i++ {
		for j := 0; j <= m; j++ {
			d := make([]float64, i*j+1)
			if i == 0 || j == 0 {
				d[0] = 1
			} else {
				for k := range d {
					if k-j >= 0 && k-j < len(f[i-1][j]) {
						d[k] += f[i-1][j][k-j]
					}
					if k < len(f[i][j-1]) {
						d[k] += f[i][j-1][k]
					}
				}
			}
			f[i][j] = d
		}
	}
	return f[n][m]
}
