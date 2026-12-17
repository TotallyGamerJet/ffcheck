// Package confirm labels corpus findings.
package confirm

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/ffeval/run"
)

// Label is the outcome of confirmation.
type Label string

const (
	Confirmed   Label = "Confirmed"
	Unconfirmed Label = "Unconfirmed"
	Refuted     Label = "Refuted"
)

// Method says what evidence settled the label.
type Method string

const (
	DocumentedRule      Method = "documented_rule"
	RuntimeReproduction Method = "runtime_reproduction"
	NoEvidence          Method = "none"
)

// CorpusFinding is one ffcheck finding on a corpus module.
type CorpusFinding struct {
	Module   string      `json:"module"`
	Warning  run.Warning `json:"warning"`
	Label    Label       `json:"label"`
	Method   Method      `json:"method"`
	Evidence string      `json:"evidence"`
}

// CheckFFI003 confirms a finding if the line converts outside a SyscallN call
// and the value reaches a SyscallN call in the same function.
func CheckFFI003(w run.Warning) (Label, string) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, w.File, nil, 0)
	if err != nil {
		return Unconfirmed, "parse error: " + err.Error()
	}
	var conv *ast.CallExpr
	var fn *ast.FuncDecl
	ast.Inspect(f, func(n ast.Node) bool {
		if d, ok := n.(*ast.FuncDecl); ok {
			if fset.Position(d.Pos()).Line <= w.Line && w.Line <= fset.Position(d.End()).Line {
				fn = d
			}
		}
		if c, ok := n.(*ast.CallExpr); ok && conv == nil && fset.Position(c.Pos()).Line == w.Line && isUintptrOfUnsafe(c) {
			conv = c
		}
		return true
	})
	if conv == nil || fn == nil {
		return Refuted, "no unsafe.Pointer-to-uintptr conversion on the reported line"
	}
	insideCall, reaches := false, false
	assigned := map[string]bool{}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for i, rhs := range x.Rhs {
				if contains(rhs, conv) && i < len(x.Lhs) {
					if id, ok := x.Lhs[i].(*ast.Ident); ok {
						assigned[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for i, v := range x.Values {
				if contains(v, conv) && i < len(x.Names) {
					assigned[x.Names[i].Name] = true
				}
			}
		case *ast.CallExpr:
			if isSyscallN(x) {
				for _, a := range x.Args {
					if contains(a, conv) {
						insideCall = true
					}
				}
			}
		}
		return true
	})
	if insideCall {
		return Refuted, "the conversion is inside the SyscallN call expression"
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && isSyscallN(c) {
			for _, a := range c.Args {
				ast.Inspect(a, func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok && assigned[id.Name] {
						reaches = true
					}
					return true
				})
			}
		}
		return true
	})
	if !reaches {
		return Unconfirmed, "conversion outside the call, but the syntax tree does not show the value reaching SyscallN in the same function"
	}
	return Confirmed, "conversion stored outside the call and passed to SyscallN, against the documented rule"
}

func isUintptrOfUnsafe(c *ast.CallExpr) bool {
	id, ok := c.Fun.(*ast.Ident)
	if !ok || id.Name != "uintptr" || len(c.Args) != 1 {
		return false
	}
	inner, ok := ast.Unparen(c.Args[0]).(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := inner.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Pointer" && exprName(sel.X) == "unsafe"
}

func isSyscallN(c *ast.CallExpr) bool {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "SyscallN"
}

func exprName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func contains(root ast.Node, target ast.Node) bool {
	found := false
	ast.Inspect(root, func(n ast.Node) bool {
		if n == target {
			found = true
		}
		return !found
	})
	return found
}

// Rule returns the rule ID of a finding message such as "FFI001: ...".
func Rule(w run.Warning) string {
	if i := strings.Index(w.Message, ":"); i > 0 {
		return w.Message[:i]
	}
	return w.RuleID
}
