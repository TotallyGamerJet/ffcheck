// Package run runs the tools on the suite and labels each program.
package run

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/ffeval/suite"
)

// Warning is one tool warning, normalized to a file and line range.
type Warning struct {
	Tool    string `json:"tool"`
	File    string `json:"file"` // absolute path
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	RuleID  string `json:"rule_id"`
	Message string `json:"message"`
}

// Tool is an analyzer that the harness runs.
type Tool interface {
	Name() string
	Version() (string, error)
	// Run analyzes the packages matching patterns in the module at dir.
	Run(dir string, patterns ...string) ([]Warning, error)
}

// Outcome is a program's label for one tool.
type Outcome int

const (
	TP Outcome = iota
	FP
	FN
	TN
)

func (o Outcome) String() string { return [...]string{"TP", "FP", "FN", "TN"}[o] }

// Correct reports whether the tool was right about the program.
func (o Outcome) Correct() bool { return o == TP || o == TN }

// Matcher applies the matching rule.
type Matcher struct {
	Root string // absolute
}

// Flagged reports whether any warning lies on the program's defined line.
func (m Matcher) Flagged(e suite.Entry, ws []Warning) bool {
	want := filepath.Join(m.Root, e.ExpectedFile)
	for _, w := range ws {
		if w.File == want && w.Line <= e.ExpectedLine && e.ExpectedLine <= w.EndLine {
			return true
		}
	}
	return false
}

// Match labels the program.
func (m Matcher) Match(e suite.Entry, ws []Warning) Outcome {
	f := m.Flagged(e, ws)
	switch {
	case e.Violating && f:
		return TP
	case e.Violating:
		return FN
	case f:
		return FP
	}
	return TN
}

func output(dir string, name string, args ...string) (stdout, stderr []byte, err error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	return o.Bytes(), e.Bytes(), err
}

// analysisJSON maps package to analyzer to diagnostics.
type analysisJSON map[string]map[string]json.RawMessage

type jsonDiag struct {
	Posn    string `json:"posn"`
	Message string `json:"message"`
}

// ParseAnalysisJSON reads one or more JSON objects, skipping the "# package"
// lines that go vet prints between them.
func ParseAnalysisJSON(tool string, data []byte) ([]Warning, error) {
	var buf bytes.Buffer
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		if !strings.HasPrefix(sc.Text(), "#") {
			buf.WriteString(sc.Text() + "\n")
		}
	}
	dec := json.NewDecoder(&buf)
	var ws []Warning
	for dec.More() {
		var obj analysisJSON
		if err := dec.Decode(&obj); err != nil {
			return nil, fmt.Errorf("%s: %w", tool, err)
		}
		for _, byAnalyzer := range obj {
			for name, raw := range byAnalyzer {
				var diags []jsonDiag
				if err := json.Unmarshal(raw, &diags); err != nil {
					continue // an {"error": ...} entry, not diagnostics
				}
				for _, d := range diags {
					file, line, err := splitPosn(d.Posn)
					if err != nil {
						return nil, err
					}
					rule := name
					if i := strings.Index(d.Message, ":"); tool == "ffcheck" && i > 0 {
						rule = d.Message[:i]
					}
					ws = append(ws, Warning{Tool: tool, File: file, Line: line, EndLine: line, RuleID: rule, Message: d.Message})
				}
			}
		}
	}
	return ws, nil
}

func splitPosn(posn string) (string, int, error) {
	parts := strings.Split(posn, ":")
	if len(parts) < 3 {
		return "", 0, fmt.Errorf("bad position %q", posn)
	}
	line, err := strconv.Atoi(parts[len(parts)-2])
	if err != nil {
		return "", 0, fmt.Errorf("bad position %q", posn)
	}
	return strings.Join(parts[:len(parts)-2], ":"), line, nil
}
