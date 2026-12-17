// Package report converts findings to diagnostics and SARIF.
package report

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/internal/model"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
)

// OutputFormat selects how the standalone command prints results.
type OutputFormat int

const (
	Text OutputFormat = iota
	JSON
	SARIF
)

// Reporter reports findings to the analysis driver and writes SARIF.
type Reporter struct{}

// Report turns each finding into a diagnostic, in source order.
func (Reporter) Report(pass *analysis.Pass, fs []model.Finding) {
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].Pos < fs[j].Pos })
	for _, f := range fs {
		d := analysis.Diagnostic{Pos: f.Pos, Category: f.RuleID, Message: f.Message}
		if len(f.Fix.TextEdits) > 0 {
			d.SuggestedFixes = []analysis.SuggestedFix{f.Fix}
		}
		pass.Report(d)
	}
}

// RuleInfo describes a rule for the SARIF tool component.
type RuleInfo struct{ ID, Name, Description string }

// Rules is the rule catalog written into every SARIF log.
var Rules = []RuleInfo{
	{"FFI001", "NestedUnpinnedPointer", "Go memory passed to native code contains an unpinned Go pointer."},
	{"FFI002", "RetainedUnpinnedPointer", "A Go pointer passed to a binding that retains it is neither pinned nor kept alive."},
	{"FFI003", "UintptrConversionOutsideCall", "An unsafe.Pointer-to-uintptr conversion is made outside the purego.SyscallN call expression."},
}

// WriteSARIF writes a SARIF 2.1.0 log and returns the number of results.
func (Reporter) WriteSARIF(w io.Writer, g *checker.Graph) (int, error) {
	wd, _ := os.Getwd()
	type region struct {
		StartLine   int `json:"startLine"`
		StartColumn int `json:"startColumn,omitempty"`
	}
	type artifactLocation struct {
		URI       string `json:"uri"`
		URIBaseID string `json:"uriBaseId,omitempty"`
	}
	type physicalLocation struct {
		ArtifactLocation artifactLocation `json:"artifactLocation"`
		Region           region           `json:"region"`
	}
	type location struct {
		PhysicalLocation physicalLocation `json:"physicalLocation"`
	}
	type message struct {
		Text string `json:"text"`
	}
	type result struct {
		RuleID    string     `json:"ruleId"`
		Level     string     `json:"level"`
		Message   message    `json:"message"`
		Locations []location `json:"locations"`
	}
	type rule struct {
		ID               string  `json:"id"`
		Name             string  `json:"name"`
		ShortDescription message `json:"shortDescription"`
	}
	type driver struct {
		Name           string `json:"name"`
		InformationURI string `json:"informationUri"`
		Rules          []rule `json:"rules"`
	}
	type tool struct {
		Driver driver `json:"driver"`
	}
	type run struct {
		Tool    tool     `json:"tool"`
		Results []result `json:"results"`
	}
	type log struct {
		Schema  string `json:"$schema"`
		Version string `json:"version"`
		Runs    []run  `json:"runs"`
	}

	var rs []rule
	for _, r := range Rules {
		rs = append(rs, rule{r.ID, r.Name, message{r.Description}})
	}
	results := []result{}
	for act := range g.All() {
		if !act.IsRoot || act.Analyzer.Name != "ffcheck" {
			continue
		}
		for _, d := range act.Diagnostics {
			pos := act.Package.Fset.Position(d.Pos)
			uri := pos.Filename
			base := ""
			if rel, err := filepath.Rel(wd, uri); err == nil && !strings.HasPrefix(rel, "..") {
				uri, base = filepath.ToSlash(rel), "%SRCROOT%"
			}
			results = append(results, result{
				RuleID:    d.Category,
				Level:     "error",
				Message:   message{d.Message},
				Locations: []location{{physicalLocation{artifactLocation{uri, base}, region{pos.Line, pos.Column}}}},
			})
		}
	}
	sort.SliceStable(results, func(i, j int) bool {
		a, b := results[i].Locations[0].PhysicalLocation, results[j].Locations[0].PhysicalLocation
		if a.ArtifactLocation.URI != b.ArtifactLocation.URI {
			return a.ArtifactLocation.URI < b.ArtifactLocation.URI
		}
		return a.Region.StartLine < b.Region.StartLine
	})
	out := log{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs: []run{{
			Tool:    tool{driver{Name: "ffcheck", InformationURI: "https://github.com/TotallyGamerJet/ffcheck", Rules: rs}},
			Results: results,
		}},
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return len(results), enc.Encode(out)
}
