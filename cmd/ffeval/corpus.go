package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TotallyGamerJet/ffcheck/ffeval/corpus"
	"github.com/TotallyGamerJet/ffcheck/ffeval/run"
)

// CorpusSeed seeds the corpus shuffle.
const CorpusSeed = 690

func cmdCorpus(args []string) error {
	fs := flag.NewFlagSet("corpus", flag.ExitOnError)
	out := fs.String("out", "", "output directory")
	n := fs.Int("n", 100, "modules to accept")
	workers := fs.Int("workers", 6, "modules checked in parallel per batch")
	maxGB := fs.Float64("maxgb", 40, "clear the isolated caches after a batch once they pass this size")
	ffbin := fs.String("ffcheck", "", "ffcheck binary built from the frozen commit")
	fs.Parse(args)
	if *out == "" || *ffbin == "" {
		return fmt.Errorf("-out and -ffcheck are required")
	}
	abs, err := filepath.Abs(*out)
	if err != nil {
		return err
	}
	*out = abs
	for _, d := range []string{"work", "modcache", "gocache"} {
		if err := os.MkdirAll(filepath.Join(*out, d), 0o755); err != nil {
			return err
		}
	}

	framePath := filepath.Join(*out, "frame.json")
	var frame corpus.Frame
	if _, err := os.Stat(framePath); err != nil {
		html, err := corpus.Fetch()
		if err != nil {
			return err
		}
		retrieved := time.Now().UTC()
		os.WriteFile(filepath.Join(*out, "importedby.html"), []byte(html), 0o644)
		pkgs := corpus.ParseImportedBy(html)
		r := &corpus.Resolver{Proxy: "https://proxy.golang.org"}
		frame = corpus.BuildFrame(pkgs, retrieved, r, 8)
		f, _ := os.Create(framePath)
		corpus.Save(f, frame)
		f.Close()
		fmt.Printf("frame: %d packages, %d modules (retrieved %s)\n", len(frame.Packages), len(frame.Modules), retrieved.Format(time.RFC3339))
	} else if err := readJSON(framePath, &frame); err != nil {
		return err
	}

	// Batches are checked in parallel, then timed serially so downloads never
	// overlap a timing.
	order := corpus.Shuffled(frame.Modules, CorpusSeed)
	ch := &corpus.Checker{Work: filepath.Join(*out, "work"), ModCache: filepath.Join(*out, "modcache"), GoCache: filepath.Join(*out, "gocache")}
	keep := filepath.Join(*out, "sources")
	os.MkdirAll(keep, 0o755)
	rng := rand.New(rand.NewPCG(uint64(CorpusSeed), 6))
	tf, err := os.Create(filepath.Join(*out, "timings.csv"))
	if err != nil {
		return err
	}
	defer tf.Close()
	tw := csv.NewWriter(tf)
	tw.Write([]string{"module", "version", "target", "packages", "ffcheck_seconds", "govet_seconds", "ffcheck_findings", "first"})
	findings := map[string][]run.Warning{}
	var walked []*corpus.Module
	accepted := 0
	for i := 0; i < len(order) && accepted < *n; i += *workers {
		batch := order[i:min(i+*workers, len(order))]
		res := make([]corpus.Module, len(batch))
		var wg sync.WaitGroup
		for j, path := range batch {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res[j] = ch.Check(path)
			}()
		}
		wg.Wait()
		for j := range res {
			m := &res[j]
			if accepted >= *n {
				// Past the cutoff.
				os.RemoveAll(m.Dir)
				continue
			}
			walked = append(walked, m)
			if m.Status == corpus.Included {
				accepted++
				ws, ffSecs, vetSecs, first, err := timeModule(ch, m, *ffbin, rng)
				if err != nil {
					return fmt.Errorf("%s: %v", m.Path, err)
				}
				findings[m.Path] = ws
				tw.Write([]string{m.Path, m.Version, m.Target, strconv.Itoa(len(m.Packages)),
					strconv.FormatFloat(ffSecs, 'f', 3, 64), strconv.FormatFloat(vetSecs, 'f', 3, 64), strconv.Itoa(len(ws)), first})
				tw.Flush()
				if len(ws) > 0 {
					// Keep the source of modules with findings for confirmation.
					dst := filepath.Join(keep, filepath.Base(m.Dir))
					if err := os.Rename(m.Dir, dst); err != nil {
						return err
					}
					m.Dir = dst
				}
			}
			if !strings.HasPrefix(m.Dir, keep) {
				os.RemoveAll(m.Dir)
			}
			fmt.Printf("%3d %-60s %-16s accepted %d\n", len(walked), m.Path, m.Status, accepted)
		}
		if err := saveJSON(filepath.Join(*out, "walk.json"), walked); err != nil {
			return err
		}
		if err := writeJSON(filepath.Join(*out, "findings.json"), findings); err != nil {
			return err
		}
		if gb := ch.CacheGB(); gb > *maxGB {
			fmt.Printf("caches at %.1f GB: clearing\n", gb)
			if err := ch.Clear(); err != nil {
				return err
			}
		}
	}
	if accepted < *n {
		fmt.Printf("frame exhausted: %d modules accepted\n", accepted)
	}
	fmt.Printf("walked %d modules, accepted %d\n", len(walked), accepted)
	if err := ch.Clear(); err != nil {
		return err
	}
	return tw.Error()
}

// timeModule runs ffcheck and go vet on m's packages in a seeded order.
func timeModule(ch *corpus.Checker, m *corpus.Module, ffbin string, rng *rand.Rand) ([]run.Warning, float64, float64, string, error) {
	env := ch.Env(m.Target)
	var ffSecs, vetSecs float64
	var ws []run.Warning
	runFF := func() error {
		start := time.Now()
		cmd := exec.Command(ffbin, append([]string{"-json"}, m.Packages...)...)
		cmd.Env, cmd.Dir = env, m.Dir
		o, _ := cmd.Output()
		ffSecs = time.Since(start).Seconds()
		var err error
		ws, err = run.ParseAnalysisJSON("ffcheck", o)
		return err
	}
	runVet := func() {
		start := time.Now()
		cmd := exec.Command("go", append([]string{"vet"}, m.Packages...)...)
		cmd.Env, cmd.Dir = env, m.Dir
		cmd.Run() // exit status 1 only means vet reported something
		vetSecs = time.Since(start).Seconds()
	}
	if rng.IntN(2) == 0 {
		if err := runFF(); err != nil {
			return nil, 0, 0, "", err
		}
		runVet()
		return ws, ffSecs, vetSecs, "ffcheck", nil
	}
	runVet()
	if err := runFF(); err != nil {
		return nil, 0, 0, "", err
	}
	return ws, ffSecs, vetSecs, "govet", nil
}

func saveJSON(path string, v any) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return corpus.Save(f, v)
}
