package analyzer

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"

	"github.com/TotallyGamerJet/ffcheck/internal/model"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/astutil"
)

// fixer offers a fix only when it needs no guessing.
type fixer struct {
	pass *analysis.Pass
}

func (x *fixer) fix(f model.Finding, s *model.CallSite, ps []model.Provenance) analysis.SuggestedFix {
	if f.Arg < 0 || f.Arg >= len(s.ArgExprs) || s.ArgExprs[f.Arg] == nil {
		if f.RuleID == "FFI003" {
			return x.inlineConversion(f, s)
		}
		return analysis.SuggestedFix{}
	}
	arg := s.ArgExprs[f.Arg]
	switch f.RuleID {
	case "FFI001":
		base, isAddr := pointerBase(arg)
		if base == nil || (!isAddr && !isPointerLike(x.pass.TypesInfo.TypeOf(base))) {
			return analysis.SuggestedFix{}
		}
		var targets []string
		for _, path := range ps[f.Arg].Unpinned {
			if path == "" {
				return analysis.SuggestedFix{}
			}
			targets = append(targets, x.exprText(base, isAddr)+path)
		}
		return x.pinBefore(s, targets, true, "Pin the nested Go pointers with runtime.Pinner")
	case "FFI002":
		base, isAddr := pointerBase(arg)
		if base == nil {
			return analysis.SuggestedFix{}
		}
		text := x.exprText(base, false)
		if isAddr {
			text = "&" + text
		}
		return x.pinBefore(s, []string{text}, false, "Pin the pointer with runtime.Pinner for as long as native code keeps it")
	case "FFI003":
		return x.inlineConversion(f, s)
	}
	return analysis.SuggestedFix{}
}

func (x *fixer) pinBefore(s *model.CallSite, targets []string, unpin bool, msg string) analysis.SuggestedFix {
	file, stmt := x.enclosingStmt(s.Call.Pos())
	if stmt == nil {
		return analysis.SuggestedFix{}
	}
	indent := x.indentAt(stmt.Pos())
	name := x.freshName(stmt.Pos(), "pinner")
	var b bytes.Buffer
	b.WriteString("var " + name + " runtime.Pinner")
	if !unpin {
		b.WriteString(" // unpin when native code no longer uses the pointer")
	}
	b.WriteString("\n" + indent)
	for _, t := range targets {
		b.WriteString(name + ".Pin(" + t + ")\n" + indent)
	}
	if unpin {
		b.WriteString("defer " + name + ".Unpin()\n" + indent)
	}
	edits := []analysis.TextEdit{{Pos: stmt.Pos(), End: stmt.Pos(), NewText: b.Bytes()}}
	edits = append(edits, x.importEdit(file, "runtime")...)
	return analysis.SuggestedFix{Message: msg, TextEdits: edits}
}

func (x *fixer) inlineConversion(f model.Finding, s *model.CallSite) analysis.SuggestedFix {
	if f.Arg < 0 || f.Arg >= len(s.ArgExprs) {
		return analysis.SuggestedFix{}
	}
	id, ok := ast.Unparen(s.ArgExprs[f.Arg]).(*ast.Ident)
	if !ok {
		return analysis.SuggestedFix{}
	}
	v, ok := x.pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || x.uses(v) != 1 {
		return analysis.SuggestedFix{}
	}
	_, path := x.pathTo(f.Pos)
	var conv *ast.CallExpr
	var assign *ast.AssignStmt
	for _, n := range path {
		if c, ok := n.(*ast.CallExpr); ok && conv == nil && c.Lparen == f.Pos {
			conv = c
		}
		if a, ok := n.(*ast.AssignStmt); ok && assign == nil {
			assign = a
		}
	}
	if conv == nil || assign == nil || assign.Tok != token.DEFINE || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 || assign.Rhs[0] != conv {
		return analysis.SuggestedFix{}
	}
	if lhs, ok := assign.Lhs[0].(*ast.Ident); !ok || x.pass.TypesInfo.Defs[lhs] != v {
		return analysis.SuggestedFix{}
	}
	// The pointer must not change between the old conversion and the call.
	if !isSimpleOperand(conv) {
		return analysis.SuggestedFix{}
	}
	start, end := x.lineSpan(assign)
	return analysis.SuggestedFix{
		Message: "Convert to uintptr inside the purego.SyscallN call",
		TextEdits: []analysis.TextEdit{
			{Pos: start, End: end, NewText: nil},
			{Pos: id.Pos(), End: id.End(), NewText: []byte(x.source(conv))},
		},
	}
}

func isSimpleOperand(conv *ast.CallExpr) bool {
	e := ast.Expr(conv)
	for {
		c, ok := e.(*ast.CallExpr)
		if !ok || len(c.Args) != 1 {
			break
		}
		e = ast.Unparen(c.Args[0])
	}
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = ast.Unparen(u.X)
	}
	_, ok := e.(*ast.Ident)
	return ok
}

// pointerBase returns nil unless the argument, without conversions and &, is an
// identifier or selector.
func pointerBase(e ast.Expr) (base ast.Expr, isAddr bool) {
	e = ast.Unparen(e)
	for {
		c, ok := e.(*ast.CallExpr)
		if !ok || len(c.Args) != 1 || !isConversionName(c.Fun) {
			break
		}
		e = ast.Unparen(c.Args[0])
	}
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e, isAddr = ast.Unparen(u.X), true
	}
	for n := e; ; {
		switch m := n.(type) {
		case *ast.Ident:
			return e, isAddr
		case *ast.SelectorExpr:
			n = m.X
		default:
			return nil, false
		}
	}
}

func isConversionName(e ast.Expr) bool {
	switch f := ast.Unparen(e).(type) {
	case *ast.Ident:
		return f.Name == "uintptr"
	case *ast.SelectorExpr:
		if p, ok := f.X.(*ast.Ident); ok && p.Name == "unsafe" && f.Sel.Name == "Pointer" {
			return true
		}
	}
	return false
}

func (x *fixer) exprText(e ast.Expr, _ bool) string { return x.source(e) }

func (x *fixer) source(n ast.Node) string {
	tf := x.pass.Fset.File(n.Pos())
	if tf == nil {
		return types.ExprString(n.(ast.Expr))
	}
	content, err := x.pass.ReadFile(tf.Name())
	if err != nil {
		return types.ExprString(n.(ast.Expr))
	}
	return string(content[tf.Offset(n.Pos()):tf.Offset(n.End())])
}

func (x *fixer) pathTo(pos token.Pos) (*ast.File, []ast.Node) {
	for _, f := range x.pass.Files {
		if f.FileStart <= pos && pos <= f.FileEnd {
			path, _ := astutil.PathEnclosingInterval(f, pos, pos)
			return f, path
		}
	}
	return nil, nil
}

func (x *fixer) enclosingStmt(pos token.Pos) (*ast.File, ast.Stmt) {
	file, path := x.pathTo(pos)
	for i, n := range path {
		stmt, ok := n.(ast.Stmt)
		if !ok || i+1 >= len(path) {
			continue
		}
		switch path[i+1].(type) {
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			return file, stmt
		}
	}
	return file, nil
}

func (x *fixer) indentAt(pos token.Pos) string {
	tf := x.pass.Fset.File(pos)
	content, err := x.pass.ReadFile(tf.Name())
	if err != nil {
		return "\t"
	}
	off := tf.Offset(pos)
	start := off
	for start > 0 && content[start-1] != '\n' {
		start--
	}
	return string(content[start:off])
}

func (x *fixer) lineSpan(n ast.Node) (token.Pos, token.Pos) {
	tf := x.pass.Fset.File(n.Pos())
	content, err := x.pass.ReadFile(tf.Name())
	if err != nil {
		return n.Pos(), n.End()
	}
	start, end := tf.Offset(n.Pos()), tf.Offset(n.End())
	for start > 0 && (content[start-1] == ' ' || content[start-1] == '\t') {
		start--
	}
	if end < len(content) && content[end] == '\n' {
		end++
	}
	return tf.Pos(start), tf.Pos(end)
}

func (x *fixer) freshName(pos token.Pos, base string) string {
	scope := x.pass.Pkg.Scope().Innermost(pos)
	name := base
	for i := 2; scope != nil; i++ {
		if _, obj := scope.LookupParent(name, pos); obj == nil {
			break
		}
		name = base + strconv.Itoa(i)
	}
	return name
}

func (x *fixer) uses(v *types.Var) int {
	n := 0
	for _, obj := range x.pass.TypesInfo.Uses {
		if obj == v {
			n++
		}
	}
	return n
}

func (x *fixer) importEdit(file *ast.File, path string) []analysis.TextEdit {
	if file == nil {
		return nil
	}
	for _, imp := range file.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == path {
			return nil
		}
	}
	quoted := strconv.Quote(path)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		if !gd.Lparen.IsValid() {
			spec := gd.Specs[0].(*ast.ImportSpec)
			return []analysis.TextEdit{
				{Pos: gd.TokPos + token.Pos(len("import")), End: spec.Pos(), NewText: []byte(" (\n\t" + quoted + "\n\t")},
				{Pos: spec.End(), End: spec.End(), NewText: []byte("\n)")},
			}
		}
		// Insert in sorted position within the first group.
		for _, s := range gd.Specs {
			spec := s.(*ast.ImportSpec)
			if p, _ := strconv.Unquote(spec.Path.Value); p > path {
				return []analysis.TextEdit{{Pos: spec.Pos(), End: spec.Pos(), NewText: []byte(quoted + "\n\t")}}
			}
			if spec.Path.Value != "" && len(gd.Specs) > 0 && s == gd.Specs[len(gd.Specs)-1] {
				return []analysis.TextEdit{{Pos: spec.End(), End: spec.End(), NewText: []byte("\n\t" + quoted)}}
			}
		}
	}
	return []analysis.TextEdit{{Pos: file.Name.End(), End: file.Name.End(), NewText: []byte("\n\nimport " + quoted)}}
}
