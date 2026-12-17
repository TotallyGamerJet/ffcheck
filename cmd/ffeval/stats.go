package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/ffeval/run"
	"github.com/TotallyGamerJet/ffcheck/ffeval/stats"
)

var rq1Tools = []string{"ffcheck", "go vet", "gosec"}

func cmdStats(args []string) error {
	fs := flag.NewFlagSet("stats", flag.ExitOnError)
	dir := fs.String("data", "", "directory with labels.csv from ffeval rq1")
	fs.Parse(args)
	if *dir == "" {
		return fmt.Errorf("-data is required")
	}
	f, err := os.Open(filepath.Join(*dir, "labels.csv"))
	if err != nil {
		return err
	}
	rows, err := csv.NewReader(f).ReadAll()
	f.Close()
	if err != nil {
		return err
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	// outcomes[tool][program id], in a fixed program order.
	outcomes := map[string]map[string]run.Outcome{}
	var ids []string
	seen := map[string]bool{}
	for _, r := range rows[1:] {
		id, tool := r[col["id"]], r[col["tool"]]
		if outcomes[tool] == nil {
			outcomes[tool] = map[string]run.Outcome{}
		}
		outcomes[tool][id] = parseOutcome(r[col["outcome"]])
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	ordered := func(tool string) []run.Outcome {
		out := make([]run.Outcome, len(ids))
		for i, id := range ids {
			out[i] = outcomes[tool][id]
		}
		return out
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "programs: %d\n\n", len(ids))
	fmt.Fprintf(&sb, "%-8s %3s %3s %3s %3s  %-22s %-22s %-22s\n", "tool", "TP", "FP", "FN", "TN", "precision [95% CI]", "recall [95% CI]", "F1 [95% CI]")
	for _, t := range rq1Tools {
		var m stats.Metrics
		for _, o := range ordered(t) {
			m.Count(o)
		}
		plo, phi := stats.Wilson(m.TP, m.TP+m.FP, 1.96)
		rlo, rhi := stats.Wilson(m.TP, m.TP+m.FN, 1.96)
		flo, fhi := stats.BootstrapF1(ordered(t), 10000, SuiteSeed, 0.95)
		fmt.Fprintf(&sb, "%-8s %3d %3d %3d %3d  %-22s %-22s %-22s\n", t, m.TP, m.FP, m.FN, m.TN,
			ci(m.Precision(), plo, phi), ci(m.Recall(), rlo, rhi), ci(m.F1(), flo, fhi))
	}
	fmt.Fprintln(&sb)
	var tests []stats.PairedTest
	var ps []float64
	for _, b := range rq1Tools[1:] {
		t := stats.Pair("ffcheck", b, ordered("ffcheck"), ordered(b))
		tests = append(tests, t)
		ps = append(ps, t.ExactMcNemarP())
	}
	adj := stats.Holm(ps)
	for i, t := range tests {
		fmt.Fprintf(&sb, "McNemar ffcheck vs %-7s b=%d c=%d exact p=%.3g Holm p=%.3g reject H1_0: %v\n",
			t.Baseline, t.B, t.C, ps[i], adj[i], adj[i] < 0.05)
	}
	var m stats.Metrics
	for _, o := range ordered("ffcheck") {
		m.Count(o)
	}
	fmt.Fprintf(&sb, "\nNFR1 (precision >= .80 and recall >= .70): %v\n", m.Precision() >= 0.80 && m.Recall() >= 0.70)
	fmt.Print(sb.String())
	return os.WriteFile(filepath.Join(*dir, "rq1_results.txt"), []byte(sb.String()), 0o644)
}

func ci(x, lo, hi float64) string {
	if math.IsNaN(x) {
		return "undefined"
	}
	return fmt.Sprintf("%.3f [%.3f, %.3f]", x, lo, hi)
}

func parseOutcome(s string) run.Outcome {
	switch s {
	case "TP":
		return run.TP
	case "FP":
		return run.FP
	case "FN":
		return run.FN
	}
	return run.TN
}
