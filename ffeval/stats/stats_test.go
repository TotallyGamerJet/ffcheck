package stats

import (
	"math"
	"testing"

	"github.com/TotallyGamerJet/ffcheck/ffeval/run"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestWilson(t *testing.T) {
	// 8 of 10 at z = 1.96.
	lo, hi := Wilson(8, 10, 1.96)
	if !near(lo, 0.4902, 1e-3) || !near(hi, 0.9433, 1e-3) {
		t.Errorf("Wilson(8,10) = %.4f, %.4f", lo, hi)
	}
	lo, hi = Wilson(10, 10, 1.96)
	if !near(lo, 0.7225, 1e-3) || hi != 1 {
		t.Errorf("Wilson(10,10) = %.4f, %.4f", lo, hi)
	}
}

func TestMetrics(t *testing.T) {
	m := Metrics{TP: 8, FP: 2, FN: 2, TN: 8}
	if m.Precision() != 0.8 || m.Recall() != 0.8 || m.F1() != 0.8 {
		t.Errorf("got %v %v %v", m.Precision(), m.Recall(), m.F1())
	}
	if !math.IsNaN((Metrics{FN: 3}).Precision()) {
		t.Error("precision with no positives should be NaN")
	}
}

func TestExactMcNemar(t *testing.T) {
	cases := []struct {
		b, c int
		p    float64
	}{{6, 0, 0.03125}, {5, 0, 0.0625}, {3, 3, 1}, {0, 0, 1}, {10, 2, 0.0386}}
	for _, c := range cases {
		if got := ExactMcNemar(c.b, c.c); !near(got, c.p, 1e-4) {
			t.Errorf("ExactMcNemar(%d,%d) = %.5f, want %.5f", c.b, c.c, got, c.p)
		}
	}
}

func TestHolm(t *testing.T) {
	got := Holm([]float64{0.04, 0.01, 0.03})
	want := []float64{0.06, 0.03, 0.06}
	for i := range want {
		if !near(got[i], want[i], 1e-12) {
			t.Errorf("Holm = %v, want %v", got, want)
		}
	}
}

func TestPair(t *testing.T) {
	a := []run.Outcome{run.TP, run.TN, run.FN, run.TP}
	b := []run.Outcome{run.FN, run.TN, run.TP, run.FN}
	p := Pair("ffcheck", "gosec", a, b)
	if p.B != 2 || p.C != 1 {
		t.Errorf("got b=%d c=%d", p.B, p.C)
	}
}

func TestBootstrapF1IsDeterministicAndBracketsF1(t *testing.T) {
	var os []run.Outcome
	for range 8 {
		os = append(os, run.TP, run.TN)
	}
	os = append(os, run.FN, run.FP)
	lo1, hi1 := BootstrapF1(os, 2000, 42, 0.95)
	lo2, hi2 := BootstrapF1(os, 2000, 42, 0.95)
	if lo1 != lo2 || hi1 != hi2 {
		t.Error("bootstrap is not deterministic for a fixed seed")
	}
	f1 := (Metrics{TP: 8, TN: 8, FN: 1, FP: 1}).F1()
	if lo1 > f1 || hi1 < f1 {
		t.Errorf("interval [%v, %v] does not contain F1 %v", lo1, hi1, f1)
	}
}

func TestCorpusPrecision(t *testing.T) {
	c := CorpusPrecision{Confirmed: 3, Unconfirmed: 5, Refuted: 2}
	if c.Lower() != 0.3 || c.Upper() != 0.8 {
		t.Errorf("got %v %v", c.Lower(), c.Upper())
	}
}

func TestA12(t *testing.T) {
	if got := A12([]float64{3, 4}, []float64{1, 2}); got != 1 {
		t.Errorf("A12 = %v, want 1", got)
	}
	if got := A12([]float64{1, 2}, []float64{1, 2}); got != 0.5 {
		t.Errorf("A12 = %v, want 0.5", got)
	}
}

func TestDrift(t *testing.T) {
	if !Drifts([]float64{10, 11, 12, 13, 14, 15, 16, 17, 18, 19}) {
		t.Error("a steady rise should drift")
	}
	if Drifts([]float64{10, 12, 10, 12, 10, 12, 10, 12, 10, 12}) {
		t.Error("alternating values should not drift")
	}
}

func TestMannWhitney(t *testing.T) {
	var lo, hi []float64
	for i := range 10 {
		lo = append(lo, float64(i))
		hi = append(hi, float64(100+i))
	}
	// Complete separation of 10 and 10: p = 2 / C(20,10).
	if got, want := MannWhitney(hi, lo), 2.0/184756; !near(got, want, 1e-12) {
		t.Errorf("separated: got %g, want %g", got, want)
	}
	// Small exact case: x = {1, 2}, y = {3, 4}: U = 0, p = 2/6.
	if got := MannWhitney([]float64{1, 2}, []float64{3, 4}); !near(got, 1.0/3, 1e-12) {
		t.Errorf("small: got %g", got)
	}
	if got := MannWhitney([]float64{5, 5, 5}, []float64{5, 5, 5}); got != 1 {
		t.Errorf("all equal: got %g", got)
	}
}
