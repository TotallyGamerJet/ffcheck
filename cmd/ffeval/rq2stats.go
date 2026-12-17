package main

import (
	"bufio"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/ffeval/stats"
)

var benchLine = regexp.MustCompile(`^Benchmark(\w+)/sig=(\w+)-\d+\s+\d+\s+([\d.]+) ns/op\s+([\d.]+) B/op\s+([\d.]+) allocs/op`)

// Configs and signatures in report order.
var (
	rq2Configs = []string{"Purego", "Passthrough", "Checker", "Cgo"}
	rq2Sigs    = []string{"scalar", "buffer", "struct", "callback"}
)

type sample struct{ ns, bytes []float64 }

func cmdRQ2Stats(args []string) error {
	fs := flag.NewFlagSet("rq2stats", flag.ExitOnError)
	dir := fs.String("data", "", "directory written by ffeval rq2")
	fs.Parse(args)
	if *dir == "" {
		return fmt.Errorf("-data is required")
	}
	failed, err := failedRounds(filepath.Join(*dir, "rounds.log"))
	if err != nil {
		return err
	}
	files, _ := filepath.Glob(filepath.Join(*dir, "round*_*.txt"))
	sort.Strings(files)
	data := map[string]map[string]*sample{} // config, signature
	var used []string
	for _, f := range files {
		var r int
		fmt.Sscanf(filepath.Base(f), "round%02d", &r)
		if failed[r] {
			continue
		}
		used = append(used, f)
		if err := readBench(f, data); err != nil {
			return err
		}
	}
	combined := filepath.Join(*dir, "combined.txt")
	if err := concat(combined, used); err != nil {
		return err
	}

	type row struct {
		measure, sig, a, b string
		medA, medB, a12, p float64
		driftA, driftB     bool
	}
	var rows []row
	for _, measure := range []string{"ns/op", "B/op"} {
		for i, a := range rq2Configs {
			for _, b := range rq2Configs[i+1:] {
				for _, sig := range rq2Sigs {
					sa, sb := data[a][sig], data[b][sig]
					if sa == nil || sb == nil {
						return fmt.Errorf("missing data for %s or %s on %s", a, b, sig)
					}
					xa, xb := sa.ns, sb.ns
					if measure == "B/op" {
						xa, xb = sa.bytes, sb.bytes
					}
					rows = append(rows, row{measure: measure, sig: sig, a: a, b: b,
						medA: stats.Median(xa), medB: stats.Median(xb), a12: stats.A12(xb, xa),
						p: stats.MannWhitney(xa, xb), driftA: stats.Drifts(xa), driftB: stats.Drifts(xb)})
				}
			}
		}
	}
	// Holm within each measure.
	adj := make([]float64, len(rows))
	for _, measure := range []string{"ns/op", "B/op"} {
		var idx []int
		var ps []float64
		for i, r := range rows {
			if r.measure == measure {
				idx = append(idx, i)
				ps = append(ps, r.p)
			}
		}
		for k, v := range stats.Holm(ps) {
			adj[idx[k]] = v
		}
	}
	f, err := os.Create(filepath.Join(*dir, "rq2_results.csv"))
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"measure", "signature", "config_a", "config_b", "median_a", "median_b", "change_pct", "a12_b_gt_a", "p_exact_mwu", "p_holm", "reject_h2_0", "drift_a", "drift_b", "rounds"})
	for i, r := range rows {
		change := ""
		if r.medA != 0 {
			change = strconv.FormatFloat(100*(r.medB-r.medA)/r.medA, 'f', 1, 64)
		}
		w.Write([]string{r.measure, r.sig, r.a, r.b, ff(r.medA), ff(r.medB), change, ff(r.a12), fe(r.p), fe(adj[i]),
			strconv.FormatBool(adj[i] < 0.05), strconv.FormatBool(r.driftA), strconv.FormatBool(r.driftB),
			strconv.Itoa(len(data[r.a][r.sig].ns))})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	// benchstat tables, one per pair.
	for i, a := range rq2Configs {
		for _, b := range rq2Configs[i+1:] {
			out, err := exec.Command("benchstat", "-format", "csv", "-filter", ".name:("+a+" OR "+b+")",
				"-col", ".name@("+a+" "+b+")", "-row", "/sig", combined).Output()
			if err != nil {
				return fmt.Errorf("benchstat %s vs %s: %v", a, b, err)
			}
			if err := os.WriteFile(filepath.Join(*dir, "benchstat_"+strings.ToLower(a)+"_vs_"+strings.ToLower(b)+".csv"), out, 0o644); err != nil {
				return err
			}
		}
	}
	fmt.Printf("compared %d pairs from %d complete round files; results in %s\n", len(rows), len(used), filepath.Join(*dir, "rq2_results.csv"))
	return nil
}

func ff(x float64) string { return strconv.FormatFloat(x, 'f', 4, 64) }
func fe(x float64) string { return strconv.FormatFloat(x, 'g', 4, 64) }

func failedRounds(log string) (map[int]bool, error) {
	f, err := os.Open(log)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[int]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r int
		if strings.Contains(sc.Text(), "FAILED") {
			fmt.Sscanf(sc.Text(), "round %d", &r)
			out[r] = true
		}
	}
	return out, sc.Err()
}

func readBench(path string, data map[string]map[string]*sample) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := benchLine.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		ns, _ := strconv.ParseFloat(m[3], 64)
		by, _ := strconv.ParseFloat(m[4], 64)
		if data[m[1]] == nil {
			data[m[1]] = map[string]*sample{}
		}
		s := data[m[1]][m[2]]
		if s == nil {
			s = &sample{}
			data[m[1]][m[2]] = s
		}
		s.ns = append(s.ns, ns)
		s.bytes = append(s.bytes, by)
	}
	return sc.Err()
}

func concat(dst string, files []string) error {
	var sb strings.Builder
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		sb.Write(b)
	}
	return os.WriteFile(dst, []byte(sb.String()), 0o644)
}
