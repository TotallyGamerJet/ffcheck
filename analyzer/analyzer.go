// Package analyzer implements the ffcheck rules as a go/analysis Analyzer.
package analyzer

import (
	"flag"
	"go/token"
	"go/types"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/internal/model"
	"github.com/TotallyGamerJet/ffcheck/internal/report"
	"github.com/TotallyGamerJet/ffcheck/internal/rules"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ssa"
)

// DefaultRetainsDirective marks a binding whose native code keeps its pointer arguments.
const DefaultRetainsDirective = "//ffcheck:retains"

// Config configures the analyzer.
type Config struct {
	EnabledRules     []string // empty means all
	RetainsDirective string
}

// Analyzer is immutable, so packages can be analyzed in parallel.
type Analyzer struct {
	cfg      Config
	rules    []rules.Rule
	reporter report.Reporter
}

// New returns the go/analysis Analyzer for ffcheck.
func New(cfg Config) *analysis.Analyzer {
	if cfg.RetainsDirective == "" {
		cfg.RetainsDirective = DefaultRetainsDirective
	}
	a := &Analyzer{cfg: cfg}
	aa := &analysis.Analyzer{
		Name:      "ffcheck",
		Doc:       doc,
		URL:       "https://github.com/TotallyGamerJet/ffcheck",
		Run:       a.run,
		Requires:  []*analysis.Analyzer{buildssa.Analyzer, inspect.Analyzer},
		FactTypes: []analysis.Fact{new(PassesToNativeFact)},
	}
	aa.Flags.Init("ffcheck", flag.ContinueOnError)
	aa.Flags.Func("rules", "comma-separated rule IDs to apply (default all: FFI001,FFI002,FFI003)", func(s string) error {
		a.cfg.EnabledRules = strings.Split(s, ",")
		return nil
	})
	aa.Flags.StringVar(&a.cfg.RetainsDirective, "retains", cfg.RetainsDirective, "comment directive that marks a binding as retaining its pointer arguments")
	return aa
}

const doc = `check Go foreign function calls made through purego

ffcheck reports three kinds of violations at purego call sites:

FFI001  Go memory that holds unpinned Go pointers is passed to native code.
FFI002  A Go pointer is passed to a binding marked //ffcheck:retains without
        runtime.Pinner or runtime.KeepAlive.
FFI003  An unsafe.Pointer-to-uintptr conversion is made outside the
        purego.SyscallN call expression.

An argument whose origin cannot be determined never produces a finding.`

func (a *Analyzer) run(pass *analysis.Pass) (any, error) {
	rs, err := rules.Select(a.cfg.EnabledRules)
	if err != nil {
		return nil, err
	}
	a.reporter.Report(pass, newPackageCheck(pass, a.cfg).Run(rs))
	return nil, nil
}

// PackageCheck holds the state for one package.
type PackageCheck struct {
	pass     *analysis.Pass
	detector *CallSiteDetector
	tracker  *ProvenanceTracker
	fixer    *fixer
}

func newPackageCheck(pass *analysis.Pass, cfg Config) *PackageCheck {
	d := newCallSiteDetector(pass, cfg.RetainsDirective)
	return &PackageCheck{
		pass:     pass,
		detector: d,
		tracker:  newProvenanceTracker(pass, d),
		fixer:    &fixer{pass: pass},
	}
}

// Run returns the findings in source order.
func (c *PackageCheck) Run(rs []rules.Rule) []model.Finding {
	fns := c.pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA).SrcFuncs
	sites := c.detector.Detect(fns)
	c.tracker.summarizeAll(fns, sites)
	sites = append(sites, c.detector.factSites(fns, c.tracker)...)
	c.exportFacts(fns)

	// Report each rule once per position.
	type key struct {
		rule string
		pos  token.Pos
	}
	seen := make(map[key]bool)
	var out []model.Finding
	for i := range sites {
		s := &sites[i]
		provs := c.tracker.traceSite(s)
		for _, r := range rs {
			for _, f := range r.Check(*s, provs) {
				if k := (key{f.RuleID, f.Pos}); seen[k] {
					continue
				} else {
					seen[k] = true
				}
				f.Fix = c.fixer.fix(f, s, provs)
				out = append(out, f)
			}
		}
	}
	return out
}

func (c *PackageCheck) exportFacts(fns []*ssa.Function) {
	for _, fn := range fns {
		obj, ok := fn.Object().(*types.Func)
		if !ok || obj.Pkg() != c.pass.Pkg {
			continue
		}
		if s := c.tracker.summaries[fn]; len(s.NativeParams) > 0 {
			c.pass.ExportObjectFact(obj, &PassesToNativeFact{Params: s.NativeParams, Retained: s.RetainedParams})
		}
	}
}
