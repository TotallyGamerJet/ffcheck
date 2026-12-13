package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

func cmdRQ2(args []string) error {
	fs := flag.NewFlagSet("rq2", flag.ExitOnError)
	out := fs.String("out", "", "output directory for raw benchmark files")
	rounds := fs.Int("rounds", 10, "number of rounds, fixed in advance")
	seed := fs.Int64("seed", SuiteSeed, "seed for binary order and -test.shuffle")
	benchtime := fs.String("benchtime", "1s", "-test.benchtime for every benchmark")
	fs.Parse(args)
	if *out == "" {
		return fmt.Errorf("-out is required")
	}
	abs, err := filepath.Abs(*out)
	if err != nil {
		return err
	}
	*out = abs
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	bins := map[string]string{"plain": filepath.Join(*out, "bench_plain.test"), "checker": filepath.Join(*out, "bench_checker.test")}
	for name, bin := range bins {
		args := []string{"test", "-c", "-o", bin}
		if name == "checker" {
			args = append(args, "-tags", "ffcheck")
		}
		args = append(args, "./ffeval/bench")
		if b, err := exec.Command("go", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("building %s: %v\n%s", name, err, b)
		}
	}
	rng := rand.New(rand.NewPCG(uint64(*seed), 4))
	log, err := os.Create(filepath.Join(*out, "rounds.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	fmt.Fprintf(log, "seed %d rounds %d benchtime %s\n", *seed, *rounds, *benchtime)
	for r := 1; r <= *rounds; r++ {
		order := []string{"plain", "checker"}
		rng.Shuffle(2, func(i, j int) { order[i], order[j] = order[j], order[i] })
		shuffle := rng.Int64N(1 << 31)
		fmt.Fprintf(log, "round %d order %v shuffle %d\n", r, order, shuffle)
		for _, name := range order {
			cmd := exec.Command(bins[name], "-test.run=^$", "-test.bench=.", "-test.benchmem",
				"-test.count=1", "-test.benchtime="+*benchtime, "-test.shuffle="+strconv.FormatInt(shuffle, 10))
			cmd.Dir = "ffeval/bench"
			b, err := cmd.CombinedOutput()
			path := filepath.Join(*out, fmt.Sprintf("round%02d_%s.txt", r, name))
			if werr := os.WriteFile(path, b, 0o644); werr != nil {
				return werr
			}
			if err != nil {
				// Discard failed rounds.
				fmt.Fprintf(log, "round %d %s FAILED: %v\n", r, name, err)
			}
		}
		fmt.Printf("round %d of %d done\n", r, *rounds)
	}
	return nil
}
