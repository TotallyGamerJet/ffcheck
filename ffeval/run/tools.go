package run

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// FfcheckTool runs the ffcheck binary with the standard driver's -json flag.
type FfcheckTool struct {
	Binary string
	Commit string
}

func (t FfcheckTool) Name() string             { return "ffcheck" }
func (t FfcheckTool) Version() (string, error) { return t.Commit, nil }

func (t FfcheckTool) Run(dir string, patterns ...string) ([]Warning, error) {
	out, stderr, err := output(dir, t.Binary, append([]string{"-json"}, patterns...)...)
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("ffcheck: %v: %s", err, stderr)
	}
	return ParseAnalysisJSON("ffcheck", out)
}

// GoVetTool runs go vet with its default analyzers.
type GoVetTool struct{}

func (GoVetTool) Name() string { return "go vet" }

func (GoVetTool) Version() (string, error) {
	out, err := exec.Command("go", "env", "GOVERSION").Output()
	return strings.TrimSpace(string(out)), err
}

func (GoVetTool) Run(dir string, patterns ...string) ([]Warning, error) {
	// go vet -json writes its results to standard error and exits 0.
	_, stderr, err := output(dir, "go", append([]string{"vet", "-json"}, patterns...)...)
	if err != nil {
		return nil, fmt.Errorf("go vet: %v: %s", err, stderr)
	}
	return ParseAnalysisJSON("go vet", stderr)
}

// GosecTool runs gosec with its default rules.
type GosecTool struct {
	Binary string
}

func (GosecTool) Name() string { return "gosec" }

func (t GosecTool) Version() (string, error) {
	// A binary built with go install reports "dev", so read the module version.
	out, err := exec.Command("go", "version", "-m", t.Binary).Output()
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) >= 3 && f[0] == "mod" {
			return f[2], nil
		}
	}
	return "", fmt.Errorf("gosec: no module version in %s", t.Binary)
}

type gosecReport struct {
	Issues []struct {
		RuleID  string `json:"rule_id"`
		Details string `json:"details"`
		File    string `json:"file"`
		Line    string `json:"line"`
	} `json:"Issues"`
}

func (t GosecTool) Run(dir string, patterns ...string) ([]Warning, error) {
	out, stderr, err := output(dir, t.Binary, append([]string{"-fmt=json", "-no-fail", "-quiet"}, patterns...)...)
	if err != nil {
		return nil, fmt.Errorf("gosec: %v: %s", err, stderr)
	}
	if len(strings.TrimSpace(string(out))) == 0 {
		return nil, nil
	}
	var r gosecReport
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, fmt.Errorf("gosec: %w", err)
	}
	var ws []Warning
	for _, is := range r.Issues {
		lo, hi, err := lineRange(is.Line)
		if err != nil {
			return nil, err
		}
		ws = append(ws, Warning{Tool: "gosec", File: is.File, Line: lo, EndLine: hi, RuleID: is.RuleID, Message: is.Details})
	}
	return ws, nil
}

// lineRange parses gosec's "12" or "12-14".
func lineRange(s string) (int, int, error) {
	a, b, found := strings.Cut(s, "-")
	lo, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, fmt.Errorf("bad gosec line %q", s)
	}
	if !found {
		return lo, lo, nil
	}
	hi, err := strconv.Atoi(b)
	if err != nil {
		return 0, 0, fmt.Errorf("bad gosec line %q", s)
	}
	return lo, hi, nil
}
