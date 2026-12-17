package run

import (
	"testing"

	"github.com/TotallyGamerJet/ffcheck/ffeval/suite"
)

func TestMatchRule(t *testing.T) {
	m := Matcher{Root: "/s"}
	e := suite.Entry{ExpectedFile: "dev/a/p.go", ExpectedLine: 12}
	on := []Warning{{File: "/s/dev/a/p.go", Line: 12, EndLine: 12}}
	off := []Warning{{File: "/s/dev/a/p.go", Line: 11, EndLine: 11}, {File: "/s/dev/b/p.go", Line: 12, EndLine: 12}}
	span := []Warning{{File: "/s/dev/a/p.go", Line: 10, EndLine: 13}}
	e.Violating = true
	if m.Match(e, on) != TP || m.Match(e, off) != FN || m.Match(e, span) != TP {
		t.Error("violating program labeled wrongly")
	}
	e.Violating = false
	if m.Match(e, on) != FP || m.Match(e, off) != TN {
		t.Error("correct program labeled wrongly")
	}
}

func TestParseAnalysisJSON(t *testing.T) {
	data := []byte(`# seeded/dev/a
{"seeded/dev/a":{"ffcheck":[{"posn":"/s/dev/a/p.go:12:2","message":"FFI001: argument 1 ..."}]}}
# seeded/dev/b
{"seeded/dev/b":{"ffcheck":{"error":"type error"}}}
`)
	ws, err := ParseAnalysisJSON("ffcheck", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 || ws[0].File != "/s/dev/a/p.go" || ws[0].Line != 12 || ws[0].RuleID != "FFI001" {
		t.Errorf("got %+v", ws)
	}
}

func TestLineRange(t *testing.T) {
	if lo, hi, err := lineRange("7"); err != nil || lo != 7 || hi != 7 {
		t.Error("single line")
	}
	if lo, hi, err := lineRange("7-9"); err != nil || lo != 7 || hi != 9 {
		t.Error("range")
	}
}
