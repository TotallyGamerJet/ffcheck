package analyzer_test

import (
	"testing"

	"github.com/TotallyGamerJet/ffcheck/analyzer"

	"golang.org/x/tools/go/analysis/analysistest"
)

func run(t *testing.T, pkgs ...string) {
	analysistest.Run(t, analysistest.TestData(), analyzer.New(analyzer.Config{}), pkgs...)
}

func TestFFI001(t *testing.T)   { run(t, "ffi001") }
func TestFFI002(t *testing.T)   { run(t, "ffi002") }
func TestFFI003(t *testing.T)   { run(t, "ffi003") }
func TestCrossPkg(t *testing.T) { run(t, "crosspkg/lib", "crosspkg/app") }
func TestPilot(t *testing.T)    { run(t, "pilot") }

func TestSuggestedFixes(t *testing.T) {
	analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), analyzer.New(analyzer.Config{}), "fixes")
}

func TestRulesFlag(t *testing.T) {
	a := analyzer.New(analyzer.Config{EnabledRules: []string{"FFI003"}})
	analysistest.Run(t, analysistest.TestData(), a, "onlyffi003")
}
