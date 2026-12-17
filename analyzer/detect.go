package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/internal/model"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/types/typeutil"
)

const puregoPath = "github.com/ebitengine/purego"

// CallSiteDetector finds calls that pass arguments to native code.
type CallSiteDetector struct {
	pass      *analysis.Pass
	directive string
	bindings  map[*types.Var]*model.Binding
	calls     map[token.Pos]ssa.CallInstruction // keyed by Lparen
	exprs     map[token.Pos]*ast.CallExpr
}

func newCallSiteDetector(pass *analysis.Pass, directive string) *CallSiteDetector {
	return &CallSiteDetector{
		pass:      pass,
		directive: directive,
		bindings:  make(map[*types.Var]*model.Binding),
		calls:     make(map[token.Pos]ssa.CallInstruction),
		exprs:     make(map[token.Pos]*ast.CallExpr),
	}
}

// Detect returns the SyscallN and binding call sites in fns.
func (d *CallSiteDetector) Detect(fns []*ssa.Function) []model.CallSite {
	for _, fn := range fns {
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				if ci, ok := instr.(ssa.CallInstruction); ok && ci.Common().Pos().IsValid() {
					d.calls[ci.Common().Pos()] = ci
				}
			}
		}
	}
	retains := d.retainingVars()
	ins := d.pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	// Record bindings first so calls before the registration are found.
	ins.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		call := n.(*ast.CallExpr)
		d.exprs[call.Lparen] = call
		if b := d.recordBinding(call); b != nil {
			b.Retains = retains[b.Var]
		}
	})

	var sites []model.CallSite
	ins.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		call := n.(*ast.CallExpr)
		ci := d.calls[call.Lparen]
		if ci == nil {
			return
		}
		if isPurego(typeutil.Callee(d.pass.TypesInfo, call), "SyscallN") {
			sites = append(sites, d.syscallSite(call, ci))
			return
		}
		if v := varOf(d.pass.TypesInfo, call.Fun); v != nil {
			if b := d.bindings[v]; b != nil {
				sites = append(sites, d.bindingSite(call, ci, b))
			}
		}
	})
	return sites
}

func (d *CallSiteDetector) recordBinding(call *ast.CallExpr) *model.Binding {
	fn := typeutil.Callee(d.pass.TypesInfo, call)
	var kind model.EntryKind
	switch {
	case isPurego(fn, "RegisterFunc"):
		kind = model.RegisterFunc
	case isPurego(fn, "RegisterLibFunc"):
		kind = model.RegisterLibFunc
	default:
		return nil
	}
	if len(call.Args) == 0 {
		return nil
	}
	u, ok := ast.Unparen(call.Args[0]).(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return nil
	}
	v := varOf(d.pass.TypesInfo, u.X)
	if v == nil {
		return nil
	}
	sig, _ := v.Type().Underlying().(*types.Signature)
	if sig == nil {
		return nil
	}
	b := &model.Binding{Var: v, Signature: sig, Kind: kind}
	d.bindings[v] = b
	return b
}

func (d *CallSiteDetector) retainingVars() map[*types.Var]bool {
	out := make(map[*types.Var]bool)
	mark := func(names []*ast.Ident, groups ...*ast.CommentGroup) {
		if !d.hasDirective(groups...) {
			return
		}
		for _, name := range names {
			if v, ok := d.pass.TypesInfo.Defs[name].(*types.Var); ok {
				out[v] = true
			}
		}
	}
	for _, f := range d.pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GenDecl:
				if n.Tok != token.VAR {
					return true
				}
				for _, spec := range n.Specs {
					vs := spec.(*ast.ValueSpec)
					groups := []*ast.CommentGroup{vs.Doc, vs.Comment}
					if len(n.Specs) == 1 {
						groups = append(groups, n.Doc)
					}
					mark(vs.Names, groups...)
				}
			case *ast.Field:
				mark(n.Names, n.Doc, n.Comment)
			}
			return true
		})
	}
	return out
}

func (d *CallSiteDetector) hasDirective(groups ...*ast.CommentGroup) bool {
	for _, g := range groups {
		if g == nil {
			continue
		}
		for _, c := range g.List {
			text := strings.TrimSpace(c.Text)
			if text == d.directive || strings.HasPrefix(text, d.directive+" ") {
				return true
			}
		}
	}
	return false
}

func (d *CallSiteDetector) syscallSite(call *ast.CallExpr, ci ssa.CallInstruction) model.CallSite {
	s := d.site(call, ci, model.SyscallN)
	common := ci.Common()
	if len(common.Args) < 2 {
		return s
	}
	elems := varargs(common.Args[1])
	for i, v := range elems {
		if v == nil {
			continue
		}
		s.Args = append(s.Args, v)
		s.ArgIdx = append(s.ArgIdx, i+2) // fn is argument 1
		var e ast.Expr
		if !call.Ellipsis.IsValid() && i+1 < len(call.Args) {
			e = call.Args[i+1]
		}
		s.ArgExprs = append(s.ArgExprs, e)
	}
	return s
}

func (d *CallSiteDetector) bindingSite(call *ast.CallExpr, ci ssa.CallInstruction, b *model.Binding) model.CallSite {
	s := d.site(call, ci, b.Kind)
	s.Binding = b
	n := b.Signature.Params().Len()
	if b.Signature.Variadic() && !call.Ellipsis.IsValid() {
		n-- // only fixed parameters are checked
	}
	args := ci.Common().Args
	for i := 0; i < n && i < len(args) && i < len(call.Args); i++ {
		s.Args = append(s.Args, args[i])
		s.ArgIdx = append(s.ArgIdx, i+1)
		s.ArgExprs = append(s.ArgExprs, call.Args[i])
	}
	return s
}

func (d *CallSiteDetector) factSites(fns []*ssa.Function, t *ProvenanceTracker) []model.CallSite {
	var sites []model.CallSite
	for _, fn := range fns {
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				ci, ok := instr.(ssa.CallInstruction)
				if !ok {
					continue
				}
				callee := ci.Common().StaticCallee()
				if callee == nil {
					continue
				}
				params := t.nativeParams(callee)
				if len(params) == 0 {
					continue
				}
				call := d.exprs[ci.Common().Pos()]
				if call == nil {
					continue
				}
				s := d.site(call, ci, model.FactMarked)
				s.Callee, _ = callee.Object().(*types.Func)
				exprs := d.argExprs(call, callee)
				kept := t.retainedParams(callee)
				for _, p := range params {
					if p >= len(ci.Common().Args) {
						continue
					}
					s.Args = append(s.Args, ci.Common().Args[p])
					s.RetainsArg = append(s.RetainsArg, slices.Contains(kept, p))
					s.ArgIdx = append(s.ArgIdx, p+1)
					var e ast.Expr
					if p < len(exprs) {
						e = exprs[p]
					}
					s.ArgExprs = append(s.ArgExprs, e)
				}
				if len(s.Args) > 0 {
					sites = append(sites, s)
				}
			}
		}
	}
	return sites
}

// argExprs aligns syntax arguments with SSA arguments, which include the receiver.
func (d *CallSiteDetector) argExprs(call *ast.CallExpr, callee *ssa.Function) []ast.Expr {
	if callee.Signature.Recv() == nil {
		return call.Args
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if s := d.pass.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
			return append([]ast.Expr{sel.X}, call.Args...)
		}
	}
	return call.Args
}

func (d *CallSiteDetector) site(call *ast.CallExpr, ci ssa.CallInstruction, kind model.EntryKind) model.CallSite {
	return model.CallSite{Pos: call.Pos(), Kind: kind, Call: call, Instr: ci}
}

func isPurego(fn types.Object, name string) bool {
	f, ok := fn.(*types.Func)
	return ok && f.Pkg() != nil && f.Pkg().Path() == puregoPath && f.Name() == name
}

func varOf(info *types.Info, e ast.Expr) *types.Var {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		if v, ok := info.Uses[e].(*types.Var); ok {
			return v
		}
		v, _ := info.Defs[e].(*types.Var)
		return v
	case *ast.SelectorExpr:
		if s := info.Selections[e]; s != nil {
			v, _ := s.Obj().(*types.Var)
			return v
		}
		v, _ := info.Uses[e.Sel].(*types.Var) // pkg.Var
		return v
	}
	return nil
}

// varargs returns a variadic slice's elements in order; unresolved ones are nil.
func varargs(v ssa.Value) []ssa.Value {
	sl, ok := v.(*ssa.Slice)
	if !ok {
		return nil
	}
	arr, ok := sl.X.(*ssa.Alloc)
	if !ok {
		return nil
	}
	at, ok := arr.Type().Underlying().(*types.Pointer).Elem().Underlying().(*types.Array)
	if !ok {
		return nil
	}
	out := make([]ssa.Value, at.Len())
	for _, r := range *arr.Referrers() {
		ia, ok := r.(*ssa.IndexAddr)
		if !ok {
			continue
		}
		c, ok := ia.Index.(*ssa.Const)
		if !ok {
			continue
		}
		i := c.Int64()
		if i < 0 || int(i) >= len(out) {
			continue
		}
		for _, rr := range *ia.Referrers() {
			if st, ok := rr.(*ssa.Store); ok && st.Addr == ia {
				out[i] = st.Val
			}
		}
	}
	return out
}
