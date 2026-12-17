package main

import (
	"flag"
	"fmt"

	"github.com/TotallyGamerJet/ffcheck/ffeval/suite"
)

// sets returns the development, held-out, and rewritten programs.
func sets() (dev, held, rewritten []suite.Program) {
	g := &suite.Generator{Seed: SuiteSeed}
	dev, held = g.Split(g.Generate(suite.Cells()))
	return dev, held, g.Rewrites(held)
}

func cmdSuite(args []string) error {
	fs := flag.NewFlagSet("suite", flag.ExitOnError)
	set := fs.String("set", "dev", "dev, heldout, or confirm (held-out plus rewrites)")
	out := fs.String("out", "", "output directory")
	fs.Parse(args)
	if *out == "" {
		return fmt.Errorf("-out is required")
	}
	dev, held, rw := sets()
	var ps []suite.Program
	switch *set {
	case "dev":
		ps = dev
	case "heldout":
		ps = held
	case "confirm":
		ps = append(held, rw...)
	default:
		return fmt.Errorf("unknown set %q", *set)
	}
	if err := suite.Write(*out, ps); err != nil {
		return err
	}
	if err := suite.WriteManifest(*out, SuiteSeed, ps); err != nil {
		return err
	}
	fmt.Printf("wrote %d programs to %s\n", len(ps), *out)
	return nil
}

func cmdHash(args []string) error {
	_, held, rw := sets()
	fmt.Printf("seed %d\nheld-out (%d programs) sha256 %s\nrewrites (%d programs) sha256 %s\n",
		SuiteSeed, len(held), suite.HashSet(held), len(rw), suite.HashSet(rw))
	return nil
}
