// Command ffeval runs the ffcheck evaluation.
//
//	ffeval suite -set dev|heldout|confirm -out DIR   write programs and a manifest
//	ffeval hash                                      print the held-out hashes
//	ffeval rq1 -suite DIR -out DIR                   run the tools and label programs
//	ffeval rq2 -out DIR                              run the benchmark rounds
//	ffeval rq2stats -data DIR                        compare configurations
//	ffeval corpusstats -data DIR                     corpus precision and analysis time
//	ffeval corpus -out DIR -ffcheck BIN              sample and analyze the corpus
//	ffeval stats -data DIR                           compute the statistics
package main

import (
	"fmt"
	"os"
)

// SuiteSeed seeds the suite split and rewrites.
const SuiteSeed = 690

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "suite":
		err = cmdSuite(os.Args[2:])
	case "hash":
		err = cmdHash(os.Args[2:])
	case "rq1":
		err = cmdRQ1(os.Args[2:])
	case "rq2":
		err = cmdRQ2(os.Args[2:])
	case "stats":
		err = cmdStats(os.Args[2:])
	case "corpus":
		err = cmdCorpus(os.Args[2:])
	case "rq2stats":
		err = cmdRQ2Stats(os.Args[2:])
	case "corpusstats":
		err = cmdCorpusStats(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ffeval:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: ffeval suite|hash|rq1|stats [flags]")
	os.Exit(2)
}
