package analyzer

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/internal/model"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

// ProvenanceTracker traces arguments back to their allocations.
type ProvenanceTracker struct {
	pass      *analysis.Pass
	detector  *CallSiteDetector
	summaries map[*ssa.Function]Summary
}

// Summary records which parameters of a function reach native code.
type Summary struct {
	NativeParams   []int // SSA indexes, including the receiver
	RetainedParams []int // subset reaching a retaining binding
}

// PassesToNativeFact marks a function whose parameters reach native code.
type PassesToNativeFact struct {
	Params   []int
	Retained []int
}

func (*PassesToNativeFact) AFact() {}

func (f *PassesToNativeFact) String() string {
	s := "PassesToNative(" + joinInts(f.Params) + ")"
	if len(f.Retained) > 0 {
		s += " Retains(" + joinInts(f.Retained) + ")"
	}
	return s
}

func joinInts(xs []int) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = fmt.Sprint(x)
	}
	return strings.Join(parts, ",")
}

func newProvenanceTracker(pass *analysis.Pass, d *CallSiteDetector) *ProvenanceTracker {
	return &ProvenanceTracker{pass: pass, detector: d, summaries: make(map[*ssa.Function]Summary)}
}

// Trace returns the origin of the memory behind v, ignoring pinning.
func (t *ProvenanceTracker) Trace(v ssa.Value) model.Provenance {
	var p model.Provenance
	p.Conv = conversionOf(v)
	origin, root := t.originOf(v)
	p.Origin = origin
	if !origin.IsGo() || root == nil {
		return p
	}
	for _, c := range t.contents(root) {
		if t.isGoPointer(c.val) {
			p.HoldsGoPointers = true
		}
	}
	return p
}

func (t *ProvenanceTracker) traceSite(s *model.CallSite) []model.Provenance {
	fn := s.Instr.Parent()
	callPos := s.Instr.Common().Pos()
	pins, keeps := t.pinsAndKeeps(fn, callPos)
	out := make([]model.Provenance, len(s.Args))
	for i, v := range s.Args {
		p := t.Trace(v)
		p.Arg = i
		if p.Conv != nil && s.Call != nil {
			p.Conv.InCall = s.Call.Lparen < p.Conv.Pos && p.Conv.Pos < s.Call.Rparen
		}
		_, root := t.originOf(v)
		if root != nil {
			p.PointerPinned = pins[root]
			p.KeptAlive = keeps[root]
			if p.HoldsGoPointers {
				p.Pinned = true
				for _, c := range t.contents(root) {
					if !t.isGoPointer(c.val) {
						continue
					}
					if _, r := t.originOf(c.val); r == nil || !pins[r] {
						p.Pinned = false
						p.Unpinned = append(p.Unpinned, c.path)
					}
				}
				slices.Sort(p.Unpinned)
				p.Unpinned = slices.Compact(p.Unpinned)
			}
		}
		out[i] = p
	}
	return out
}

func (t *ProvenanceTracker) pinsAndKeeps(fn *ssa.Function, pos token.Pos) (pins, keeps map[ssa.Value]bool) {
	pins, keeps = make(map[ssa.Value]bool), make(map[ssa.Value]bool)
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
			obj, ok := callee.Object().(*types.Func)
			if !ok {
				continue
			}
			args := ci.Common().Args
			switch obj.FullName() {
			case "(*runtime.Pinner).Pin":
				if len(args) == 2 && ci.Common().Pos() < pos {
					if _, r := t.originOf(unbox(args[1])); r != nil {
						pins[r] = true
					}
				}
			case "runtime.KeepAlive":
				if len(args) == 1 && ci.Common().Pos() > pos {
					if _, r := t.originOf(unbox(args[0])); r != nil {
						keeps[r] = true
					}
				}
			}
		}
	}
	return pins, keeps
}

func unbox(v ssa.Value) ssa.Value {
	if mi, ok := v.(*ssa.MakeInterface); ok {
		return mi.X
	}
	return v
}

func conversionOf(v ssa.Value) *model.Conversion {
	for range 8 {
		switch x := v.(type) {
		case *ssa.Convert:
			if isUintptr(x.Type()) && isUnsafePointer(x.X.Type()) {
				return &model.Conversion{Pos: x.Pos()}
			}
			return nil
		case *ssa.ChangeType:
			v = x.X
		case *ssa.Phi:
			for _, e := range x.Edges {
				if c := conversionOf(e); c != nil {
					return c
				}
			}
			return nil
		default:
			return nil
		}
	}
	return nil
}

func (t *ProvenanceTracker) originOf(v ssa.Value) (model.MemOrigin, ssa.Value) {
	return t.origin(v, make(map[ssa.Value]bool))
}

func (t *ProvenanceTracker) origin(v ssa.Value, seen map[ssa.Value]bool) (model.MemOrigin, ssa.Value) {
	if v == nil || seen[v] {
		return model.Unknown, nil
	}
	seen[v] = true
	switch x := v.(type) {
	case *ssa.Alloc:
		if x.Heap {
			return model.GoHeap, x
		}
		return model.GoStack, x
	case *ssa.MakeSlice, *ssa.MakeMap, *ssa.MakeChan, *ssa.MakeClosure:
		return model.GoHeap, x
	case *ssa.Global:
		return model.GoHeap, x
	case *ssa.Convert:
		if isPointerLike(x.X.Type()) || isUintptr(x.X.Type()) {
			return t.origin(x.X, seen)
		}
	case *ssa.ChangeType:
		return t.origin(x.X, seen)
	case *ssa.FieldAddr:
		return t.origin(x.X, seen)
	case *ssa.IndexAddr:
		return t.origin(x.X, seen)
	case *ssa.Slice:
		return t.origin(x.X, seen)
	case *ssa.UnOp:
		if x.Op == token.MUL {
			if stored := t.loadedValue(x); stored != nil {
				return t.origin(stored, seen)
			}
		}
	case *ssa.Field:
		if stored := t.fieldValue(x); stored != nil {
			return t.origin(stored, seen)
		}
	case *ssa.Phi:
		var o model.MemOrigin
		var root ssa.Value
		for i, e := range x.Edges {
			eo, er := t.origin(e, seen)
			if er == nil || (i > 0 && er != root) {
				return model.Unknown, nil
			}
			o, root = eo, er
		}
		return o, root
	case *ssa.Call:
		common := x.Common()
		if b, ok := common.Value.(*ssa.Builtin); ok {
			switch b.Name() {
			case "Slice", "SliceData", "StringData", "String":
				if len(common.Args) > 0 {
					return t.origin(common.Args[0], seen)
				}
			}
			return model.Unknown, nil
		}
		if t.isNativeCall(x) {
			return model.CMemory, nil
		}
	}
	return model.Unknown, nil
}

// A pointer returned by a native call points to C memory.
func (t *ProvenanceTracker) isNativeCall(call *ssa.Call) bool {
	if e := t.detector.exprs[call.Common().Pos()]; e != nil {
		if v := varOf(t.pass.TypesInfo, e.Fun); v != nil && t.detector.bindings[v] != nil {
			return true
		}
	}
	return false
}

// loadedValue returns nil if the address is stored to more than once.
func (t *ProvenanceTracker) loadedValue(load *ssa.UnOp) ssa.Value {
	root, path, ok := addrPath(load.X)
	if !ok {
		return nil
	}
	return t.valueAt(root, path, 0)
}

func (t *ProvenanceTracker) fieldValue(f *ssa.Field) ssa.Value {
	load, ok := f.X.(*ssa.UnOp)
	if !ok || load.Op != token.MUL {
		return nil
	}
	root, path, ok := addrPath(load.X)
	if !ok {
		return nil
	}
	st, ok := f.X.Type().Underlying().(*types.Struct)
	if !ok || f.Field >= st.NumFields() {
		return nil
	}
	return t.valueAt(root, path+"."+st.Field(f.Field).Name(), 0)
}

// valueAt follows whole-struct copies such as h := holder{...}.
func (t *ProvenanceTracker) valueAt(root ssa.Value, path string, depth int) ssa.Value {
	if depth > 4 {
		return nil
	}
	var found, whole ssa.Value
	var rest string
	for _, c := range t.contents(root) {
		switch {
		case c.path == path:
			if found != nil {
				return nil
			}
			found = c.val
		case strings.HasPrefix(path, c.path) && (path[len(c.path)] == '.' || path[len(c.path)] == '['):
			if whole != nil {
				return nil
			}
			whole, rest = c.val, path[len(c.path):]
		}
	}
	if found != nil {
		if whole != nil {
			return nil // written both whole and by field
		}
		return found
	}
	if load, ok := whole.(*ssa.UnOp); ok && load.Op == token.MUL {
		if r, p, ok := addrPath(load.X); ok {
			return t.valueAt(r, p+rest, depth+1)
		}
	}
	return nil
}

type content struct {
	path string // field path from the start of the memory, such as ".title" or "[0]"
	val  ssa.Value
}

func (t *ProvenanceTracker) contents(root ssa.Value) []content {
	var out []content
	var walk func(addr ssa.Value, path string, depth int)
	walk = func(addr ssa.Value, path string, depth int) {
		if depth > 6 || addr.Referrers() == nil {
			return
		}
		for _, r := range *addr.Referrers() {
			switch r := r.(type) {
			case *ssa.Store:
				if r.Addr == addr {
					out = append(out, content{path, r.Val})
				}
			case *ssa.FieldAddr:
				walk(r, path+"."+fieldName(r), depth+1)
			case *ssa.IndexAddr:
				walk(r, path+indexText(r.Index), depth+1)
			case *ssa.Slice:
				walk(r, path, depth+1)
			case *ssa.ChangeType:
				walk(r, path, depth+1)
			case *ssa.Convert:
				if isPointerLike(r.Type()) {
					walk(r, path, depth+1)
				}
			}
		}
	}
	walk(root, "", 0)
	return out
}

func addrPath(v ssa.Value) (ssa.Value, string, bool) {
	var parts []string
	for range 8 {
		switch x := v.(type) {
		case *ssa.Alloc, *ssa.Global, *ssa.MakeSlice:
			slices.Reverse(parts)
			return x, strings.Join(parts, ""), true
		case *ssa.FieldAddr:
			parts = append(parts, "."+fieldName(x))
			v = x.X
		case *ssa.IndexAddr:
			parts = append(parts, indexText(x.Index))
			v = x.X
		case *ssa.Slice:
			v = x.X
		case *ssa.ChangeType:
			v = x.X
		default:
			return nil, "", false
		}
	}
	return nil, "", false
}

func (t *ProvenanceTracker) isGoPointer(v ssa.Value) bool {
	if !isPointerLike(v.Type()) {
		return false
	}
	o, _ := t.originOf(v)
	return o.IsGo()
}

// summarizeAll iterates to a fixed point.
func (t *ProvenanceTracker) summarizeAll(fns []*ssa.Function, sites []model.CallSite) {
	direct := make(map[*ssa.Function][]ssa.Value)
	retained := make(map[*ssa.Function][]ssa.Value)
	for _, s := range sites {
		direct[s.Instr.Parent()] = append(direct[s.Instr.Parent()], s.Args...)
		if s.Binding != nil && s.Binding.Retains {
			retained[s.Instr.Parent()] = append(retained[s.Instr.Parent()], s.Args...)
		}
	}
	for changed, rounds := true, 0; changed && rounds < 20; rounds++ {
		changed = false
		for _, fn := range fns {
			s := t.summarize(fn, direct[fn], retained[fn])
			old := t.summaries[fn]
			if !slices.Equal(s.NativeParams, old.NativeParams) || !slices.Equal(s.RetainedParams, old.RetainedParams) {
				t.summaries[fn] = s
				changed = true
			}
		}
	}
}

func (t *ProvenanceTracker) summarize(fn *ssa.Function, nativeArgs, retainedArgs []ssa.Value) Summary {
	native, kept := make(map[int]bool), make(map[int]bool)
	add := func(set map[int]bool, v ssa.Value) {
		if i := paramIndex(fn, v); i >= 0 {
			set[i] = true
		}
	}
	for _, v := range nativeArgs {
		add(native, v)
	}
	for _, v := range retainedArgs {
		add(kept, v)
	}
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			ci, ok := instr.(ssa.CallInstruction)
			if !ok {
				continue
			}
			callee := ci.Common().StaticCallee()
			if callee == nil || callee == fn {
				continue
			}
			args := ci.Common().Args
			for _, p := range t.nativeParams(callee) {
				if p < len(args) {
					add(native, args[p])
				}
			}
			for _, p := range t.retainedParams(callee) {
				if p < len(args) {
					add(kept, args[p])
				}
			}
		}
	}
	return Summary{NativeParams: sortedKeys(native), RetainedParams: sortedKeys(kept)}
}

func sortedKeys(set map[int]bool) []int {
	var out []int
	for i := range set {
		out = append(out, i)
	}
	slices.Sort(out)
	return out
}

func (t *ProvenanceTracker) nativeParams(fn *ssa.Function) []int {
	if s, ok := t.summaries[fn]; ok {
		return s.NativeParams
	}
	if f := t.importedFact(fn); f != nil {
		return f.Params
	}
	return nil
}

func (t *ProvenanceTracker) retainedParams(fn *ssa.Function) []int {
	if s, ok := t.summaries[fn]; ok {
		return s.RetainedParams
	}
	if f := t.importedFact(fn); f != nil {
		return f.Retained
	}
	return nil
}

func (t *ProvenanceTracker) importedFact(fn *ssa.Function) *PassesToNativeFact {
	obj, ok := fn.Object().(*types.Func)
	if !ok || obj.Pkg() == nil || obj.Pkg() == t.pass.Pkg {
		return nil
	}
	var fact PassesToNativeFact
	if t.pass.ImportObjectFact(obj, &fact) {
		return &fact
	}
	return nil
}

func paramIndex(fn *ssa.Function, v ssa.Value) int {
	for range 8 {
		switch x := v.(type) {
		case *ssa.Parameter:
			for i, p := range fn.Params {
				if p == x {
					return i
				}
			}
			return -1
		case *ssa.Convert:
			v = x.X
		case *ssa.ChangeType:
			v = x.X
		case *ssa.FieldAddr:
			v = x.X
		case *ssa.IndexAddr:
			v = x.X
		case *ssa.Slice:
			v = x.X
		default:
			return -1
		}
	}
	return -1
}

func fieldName(fa *ssa.FieldAddr) string {
	st, ok := fa.X.Type().Underlying().(*types.Pointer).Elem().Underlying().(*types.Struct)
	if !ok || fa.Field >= st.NumFields() {
		return fmt.Sprintf("field%d", fa.Field)
	}
	return st.Field(fa.Field).Name()
}

func indexText(v ssa.Value) string {
	if c, ok := v.(*ssa.Const); ok && c.Value != nil && c.Value.Kind() == constant.Int {
		return "[" + c.Value.ExactString() + "]"
	}
	return "[i]"
}

func isPointerLike(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature:
		return true
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
	}
	return false
}

func isUintptr(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.Uintptr
}

func isUnsafePointer(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.UnsafePointer
}
