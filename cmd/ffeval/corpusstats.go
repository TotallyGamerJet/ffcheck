package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/ffeval/stats"
)

func cmdCorpusStats(args []string) error {
	fs := flag.NewFlagSet("corpusstats", flag.ExitOnError)
	dir := fs.String("data", "", "directory with labels.csv and timings.csv")
	fs.Parse(args)
	if *dir == "" {
		return fmt.Errorf("-data is required")
	}
	labels, err := readCSV(filepath.Join(*dir, "labels.csv"))
	if err != nil {
		return err
	}
	timings, err := readCSV(filepath.Join(*dir, "timings.csv"))
	if err != nil {
		return err
	}
	var b strings.Builder

	var cp stats.CorpusPrecision
	modules := map[string]bool{}
	confirmedModules := map[string]bool{}
	for _, r := range labels {
		modules[r["module"]] = true
		switch r["label"] {
		case "Confirmed":
			cp.Confirmed++
			confirmedModules[r["module"]] = true
		case "Unconfirmed":
			cp.Unconfirmed++
		case "Refuted":
			cp.Refuted++
		default:
			return fmt.Errorf("unknown label %q", r["label"])
		}
	}
	n := cp.Total()
	loL, hiL := stats.Wilson(cp.Confirmed, n, 1.96)
	loU, hiU := stats.Wilson(cp.Confirmed+cp.Unconfirmed, n, 1.96)
	fmt.Fprintf(&b, "corpus modules analyzed: %d\n", len(timings))
	fmt.Fprintf(&b, "distinct findings: %d in %d modules (%d Confirmed, %d Unconfirmed, %d Refuted)\n",
		n, len(modules), cp.Confirmed, cp.Unconfirmed, cp.Refuted)
	fmt.Fprintf(&b, "modules with a Confirmed finding: %d\n", len(confirmedModules))
	fmt.Fprintf(&b, "precision lower bound %.3f [%.3f, %.3f]\n", cp.Lower(), loL, hiL)
	fmt.Fprintf(&b, "precision upper bound %.3f [%.3f, %.3f]\n\n", cp.Upper(), loU, hiU)

	var ff, vet, ratios []float64
	for _, r := range timings {
		a, err1 := strconv.ParseFloat(r["ffcheck_seconds"], 64)
		v, err2 := strconv.ParseFloat(r["govet_seconds"], 64)
		if err1 != nil || err2 != nil || v <= 0 {
			return fmt.Errorf("bad timing row for %s", r["module"])
		}
		ff, vet, ratios = append(ff, a), append(vet, v), append(ratios, a/v)
	}
	over := 0
	for _, x := range ratios {
		if x > 2 {
			over++
		}
	}
	medFF, medVet := stats.Median(ff), stats.Median(vet)
	lo, hi := bootstrapMedianRatio(ff, vet, 10000, CorpusSeed)
	fmt.Fprintf(&b, "analysis time (s): ffcheck median %.3f, go vet median %.3f\n", medFF, medVet)
	fmt.Fprintf(&b, "ratio of medians %.2f [bootstrap 95%% %.2f, %.2f]\n", medFF/medVet, lo, hi)
	fmt.Fprintf(&b, "median per-module ratio %.2f; modules over 2x: %d of %d\n", stats.Median(ratios), over, len(ratios))
	fmt.Fprintf(&b, "NFR2 analysis time (ratio of medians <= about 2): %v\n", medFF/medVet <= 2)

	fmt.Print(b.String())
	return os.WriteFile(filepath.Join(*dir, "corpus_results.txt"), []byte(b.String()), 0o644)
}

// bootstrapMedianRatio returns a 95% percentile interval of median(ff)/median(vet).
func bootstrapMedianRatio(ff, vet []float64, reps int, seed uint64) (lo, hi float64) {
	rng := rand.New(rand.NewPCG(seed, 7))
	n := len(ff)
	out := make([]float64, reps)
	a, v := make([]float64, n), make([]float64, n)
	for i := range out {
		for j := range n {
			k := rng.IntN(n)
			a[j], v[j] = ff[k], vet[k]
		}
		out[i] = stats.Median(a) / stats.Median(v)
	}
	slices.Sort(out)
	return out[int(0.025*float64(reps))], out[int(0.975*float64(reps))-1]
}

func readCSV(path string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}
	var rows []map[string]string
	for _, rec := range recs[1:] {
		m := map[string]string{}
		for i, h := range recs[0] {
			m[h] = rec[i]
		}
		rows = append(rows, m)
	}
	return rows, nil
}
