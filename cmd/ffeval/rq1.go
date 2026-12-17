package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/TotallyGamerJet/ffcheck/ffeval/run"
	"github.com/TotallyGamerJet/ffcheck/ffeval/suite"
)

func cmdRQ1(args []string) error {
	fs := flag.NewFlagSet("rq1", flag.ExitOnError)
	dir := fs.String("suite", "", "suite directory written by ffeval suite")
	out := fs.String("out", "", "output directory for warnings and labels")
	ffbin := fs.String("ffcheck", "", "ffcheck binary built from the frozen commit")
	commit := fs.String("commit", "", "commit the ffcheck binary was built from")
	gosec := fs.String("gosec", "gosec", "gosec binary")
	fs.Parse(args)
	if *dir == "" || *out == "" || *ffbin == "" {
		return fmt.Errorf("-suite, -out, and -ffcheck are required")
	}
	root, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	m, err := suite.ReadManifest(root)
	if err != nil {
		return err
	}
	tools := []run.Tool{run.FfcheckTool{Binary: *ffbin, Commit: *commit}, run.GoVetTool{}, run.GosecTool{Binary: *gosec}}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	versions := map[string]string{}
	all := map[string][]run.Warning{}
	for _, t := range tools {
		v, err := t.Version()
		if err != nil {
			return err
		}
		versions[t.Name()] = v
		ws, err := t.Run(root, "./...")
		if err != nil {
			return err
		}
		all[t.Name()] = ws
	}
	// Store paths relative to the suite.
	rel := map[string][]run.Warning{}
	for name, ws := range all {
		rel[name] = []run.Warning{}
		for _, w := range ws {
			if r, err := filepath.Rel(root, w.File); err == nil {
				w.File = filepath.ToSlash(r)
			}
			rel[name] = append(rel[name], w)
		}
		sort.Slice(rel[name], func(i, j int) bool {
			a, b := rel[name][i], rel[name][j]
			if a.File != b.File {
				return a.File < b.File
			}
			if a.Line != b.Line {
				return a.Line < b.Line
			}
			return a.RuleID < b.RuleID
		})
	}
	if err := writeJSON(filepath.Join(*out, "warnings.json"), rel); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(*out, "versions.json"), versions); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(*out, "labels.csv"))
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"id", "rule", "entry", "flow", "split", "rewrite", "violating", "tool", "flagged", "outcome"})
	mt := run.Matcher{Root: root}
	for _, e := range m.Programs {
		for _, t := range tools {
			o := mt.Match(e, all[t.Name()])
			w.Write([]string{e.ID, e.Rule, e.Entry, e.Flow, e.Split, e.Rewrite, strconv.FormatBool(e.Violating),
				t.Name(), strconv.FormatBool(mt.Flagged(e, all[t.Name()])), o.String()})
		}
	}
	w.Flush()
	fmt.Printf("labeled %d programs with %d tools in %s\n", len(m.Programs), len(tools), *out)
	return w.Error()
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
