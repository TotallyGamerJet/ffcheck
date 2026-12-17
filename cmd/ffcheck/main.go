// Command ffcheck checks purego call sites, standalone or through go vet -vettool.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/analyzer"
	"github.com/TotallyGamerJet/ffcheck/internal/report"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/analysis/singlechecker"
	"golang.org/x/tools/go/packages"
)

// Command is the ffcheck program.
type Command struct {
	format   report.OutputFormat
	cfg      analyzer.Config
	reporter report.Reporter
}

func main() { os.Exit((&Command{}).Run(os.Args[1:])) }

// Run runs the SARIF driver or the standard driver.
func (c *Command) Run(args []string) int {
	if len(args) > 0 && (args[0] == "-format=sarif" || args[0] == "--format=sarif") {
		c.format = report.SARIF
		return c.runSARIF(os.Stdout, args[1:])
	}
	singlechecker.Main(analyzer.New(c.cfg))
	return 0
}

func (c *Command) runSARIF(w io.Writer, args []string) int {
	var patterns []string
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "-rules="):
			c.cfg.EnabledRules = strings.Split(strings.TrimPrefix(a, "-rules="), ",")
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "ffcheck: flag %s is not supported with -format=sarif\n", a)
			return 2
		default:
			patterns = append(patterns, a)
		}
	}
	if len(patterns) == 0 {
		patterns = []string{"."}
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadAllSyntax, Tests: false}, patterns...)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ffcheck:", err)
		return 1
	}
	if packages.PrintErrors(pkgs) > 0 {
		return 1
	}
	g, err := checker.Analyze([]*analysis.Analyzer{analyzer.New(c.cfg)}, pkgs, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ffcheck:", err)
		return 1
	}
	n, err := c.reporter.WriteSARIF(w, g)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ffcheck:", err)
		return 1
	}
	if n > 0 {
		return 3
	}
	return 0
}
