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

	"ffcheck/ffeval/corpus"
	"ffcheck/ffeval/run"
)

// CorpusSeed seeds the corpus shuffle.
const CorpusSeed = 690

func cmdCorpus(args []string) error {
	fs := flag.NewFlagSet("corpus", flag.ExitOnError)
	out := fs.String("out", "", "output directory")
	n := fs.Int("n", 100, "modules to accept")
	workers := fs.Int("workers", 6, "parallel module checks")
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
	for _, d := range []string{"work", "modcache"} {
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

	order := corpus.Shuffled(frame.Modules, CorpusSeed)
	ch := &corpus.Checker{Work: filepath.Join(*out, "work"), ModCache: filepath.Join(*out, "modcache")}
	results := make([]*corpus.Module, len(order))
	done := make([]chan struct{}, len(order))
	for i := range done {
		done[i] = make(chan struct{})
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for range *workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				m := ch.Check(order[i])
				results[i] = &m
				close(done[i])
			}
		}()
	}
	accepted := 0
	walked := 0
	dispatched := 0
	for walked < len(order) && accepted < *n {
		for dispatched < len(order) && dispatched < walked+*workers*2 {
			next <- dispatched
			dispatched++
		}
		<-done[walked]
		m := results[walked]
		if m.Status == corpus.Included {
			accepted++
		}
		fmt.Printf("%3d %-60s %-16s accepted %d\n", walked+1, m.Path, m.Status, accepted)
		walked++
	}
	close(next)
	wg.Wait()
	walkedMods := make([]*corpus.Module, 0, walked)
	for _, m := range results[:walked] {
		walkedMods = append(walkedMods, m)
	}
	f, _ := os.Create(filepath.Join(*out, "walk.json"))
	corpus.Save(f, walkedMods)
	f.Close()
	if accepted < *n {
		fmt.Printf("frame exhausted: %d modules accepted\n", accepted)
	}

	rng := rand.New(rand.NewPCG(uint64(CorpusSeed), 6))
	tf, err := os.Create(filepath.Join(*out, "timings.csv"))
	if err != nil {
		return err
	}
	defer tf.Close()
	tw := csv.NewWriter(tf)
	tw.Write([]string{"module", "version", "target", "packages", "ffcheck_seconds", "govet_seconds", "ffcheck_findings"})
	findings := map[string][]run.Warning{}
	for _, m := range walkedMods {
		if m.Status != corpus.Included {
			continue
		}
		env := checkEnv(ch, m.Target)
		var ffSecs, vetSecs float64
		var ws []run.Warning
		runFF := func() error {
			start := time.Now()
			cmd := exec.Command(*ffbin, append([]string{"-json"}, m.Packages...)...)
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
				return fmt.Errorf("%s: %v", m.Path, err)
			}
			runVet()
		} else {
			runVet()
			if err := runFF(); err != nil {
				return fmt.Errorf("%s: %v", m.Path, err)
			}
		}
		findings[m.Path] = ws
		tw.Write([]string{m.Path, m.Version, m.Target, strconv.Itoa(len(m.Packages)),
			strconv.FormatFloat(ffSecs, 'f', 3, 64), strconv.FormatFloat(vetSecs, 'f', 3, 64), strconv.Itoa(len(ws))})
		tw.Flush()
	}
	if err := writeJSON(filepath.Join(*out, "findings.json"), findings); err != nil {
		return err
	}
	fmt.Printf("walked %d modules, accepted %d\n", walked, accepted)
	return tw.Error()
}

func checkEnv(ch *corpus.Checker, target string) []string {
	goos, goarch, _ := strings.Cut(target, "/")
	return append(os.Environ(), "GOMODCACHE="+ch.ModCache, "GOFLAGS=-mod=mod", "CGO_ENABLED=0",
		"GOOS="+goos, "GOARCH="+goarch, "GOTOOLCHAIN=local", "GOWORK=off")
}
