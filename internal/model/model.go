// Package model holds the types shared by the analyzer, rules, and reporter.
package model

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

// EntryKind says how a call reaches native code.
type EntryKind int

const (
	SyscallN EntryKind = iota // purego.SyscallN
	RegisterFunc
	RegisterLibFunc
	FactMarked // a Go function whose parameters reach native code
)

func (k EntryKind) String() string {
	switch k {
	case SyscallN:
		return "purego.SyscallN"
	case RegisterFunc:
		return "purego.RegisterFunc binding"
	case RegisterLibFunc:
		return "purego.RegisterLibFunc binding"
	case FactMarked:
		return "function that passes its argument to native code"
	}
	return "unknown"
}

// MemOrigin is where the memory behind an argument was allocated.
type MemOrigin int

const (
	Unknown MemOrigin = iota
	GoHeap
	GoStack
	CMemory
)

// IsGo reports whether the memory belongs to the Go runtime.
func (o MemOrigin) IsGo() bool { return o == GoHeap || o == GoStack }

// Binding is a function variable bound by purego.
type Binding struct {
	Var       *types.Var
	Signature *types.Signature
	Kind      EntryKind
	Retains   bool
}

// CallSite is one call that passes arguments to native code.
type CallSite struct {
	Pos      token.Pos // where findings are reported
	Kind     EntryKind
	Binding  *Binding    // set for RegisterFunc and RegisterLibFunc calls
	Callee   *types.Func // set for FactMarked calls
	Call     *ast.CallExpr
	Instr    ssa.CallInstruction
	Args     []ssa.Value
	ArgExprs []ast.Expr // nil if unknown
	ArgIdx   []int
	// RetainsArg is set for FactMarked calls.
	RetainsArg []bool
}

// Conversion is an unsafe.Pointer-to-uintptr conversion that feeds an argument.
type Conversion struct {
	Pos    token.Pos
	InCall bool // inside the call expression
}

// Provenance describes the memory behind one argument of a call site.
type Provenance struct {
	Arg             int // index into CallSite.Args
	Origin          MemOrigin
	HoldsGoPointers bool
	Pinned          bool // all nested Go pointers are pinned
	PointerPinned   bool
	KeptAlive       bool
	Unpinned        []string // such as ".title"
	Conv            *Conversion
}

// Known reports whether the origin of the memory was determined.
func (p Provenance) Known() bool { return p.Origin != Unknown }

// Finding is one rule violation.
type Finding struct {
	RuleID  string
	Pos     token.Pos
	Arg     int // index into CallSite.Args, or -1
	Message string
	Fix     analysis.SuggestedFix
}
