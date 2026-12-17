// Package rules implements FFI001 to FFI003.
package rules

import (
	"fmt"
	"strings"

	"github.com/TotallyGamerJet/ffcheck/internal/model"
)

// Rule is one detection rule.
type Rule interface {
	ID() string
	Check(s model.CallSite, p []model.Provenance) []model.Finding
}

// All returns every rule in ID order.
func All() []Rule { return []Rule{NestedPointerRule{}, RetainedPointerRule{}, UintptrConversionRule{}} }

// Select returns the rules whose IDs are listed, or all rules if ids is empty.
func Select(ids []string) ([]Rule, error) {
	if len(ids) == 0 {
		return All(), nil
	}
	var out []Rule
	for _, id := range ids {
		id = strings.TrimSpace(id)
		found := false
		for _, r := range All() {
			if strings.EqualFold(r.ID(), id) {
				out = append(out, r)
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown rule %q", id)
		}
	}
	return out, nil
}

// NestedPointerRule (FFI001) flags memory that holds unpinned Go pointers.
type NestedPointerRule struct{}

func (NestedPointerRule) ID() string { return "FFI001" }

func (NestedPointerRule) Check(s model.CallSite, ps []model.Provenance) []model.Finding {
	var out []model.Finding
	for _, p := range ps {
		if !p.Known() || !p.Origin.IsGo() || !p.HoldsGoPointers || p.Pinned {
			continue
		}
		out = append(out, model.Finding{
			RuleID: "FFI001",
			Pos:    s.Pos,
			Arg:    p.Arg,
			Message: fmt.Sprintf("FFI001: argument %d passes Go memory that contains an unpinned Go pointer (%s) to native code through %s; pin the nested pointer with runtime.Pinner before the call",
				s.ArgIdx[p.Arg], strings.Join(p.Unpinned, ", "), callee(s)),
		})
	}
	return out
}

// RetainedPointerRule (FFI002) flags retained pointers that are neither pinned
// nor kept alive.
type RetainedPointerRule struct{}

func (RetainedPointerRule) ID() string { return "FFI002" }

func (RetainedPointerRule) Check(s model.CallSite, ps []model.Provenance) []model.Finding {
	retains := func(arg int) bool {
		if s.Binding != nil {
			return s.Binding.Retains
		}
		return arg < len(s.RetainsArg) && s.RetainsArg[arg]
	}
	var out []model.Finding
	for _, p := range ps {
		if !retains(p.Arg) || !p.Known() || !p.Origin.IsGo() || p.PointerPinned || p.KeptAlive {
			continue
		}
		out = append(out, model.Finding{
			RuleID: "FFI002",
			Pos:    s.Pos,
			Arg:    p.Arg,
			Message: fmt.Sprintf("FFI002: argument %d passes a Go pointer to %s, which retains it after the call, without runtime.Pinner or runtime.KeepAlive",
				s.ArgIdx[p.Arg], callee(s)),
		})
	}
	return out
}

// UintptrConversionRule (FFI003) flags uintptr conversions outside the SyscallN call.
type UintptrConversionRule struct{}

func (UintptrConversionRule) ID() string { return "FFI003" }

func (UintptrConversionRule) Check(s model.CallSite, ps []model.Provenance) []model.Finding {
	if s.Kind != model.SyscallN {
		return nil
	}
	var out []model.Finding
	for _, p := range ps {
		if p.Conv == nil || p.Conv.InCall {
			continue
		}
		out = append(out, model.Finding{
			RuleID:  "FFI003",
			Pos:     p.Conv.Pos,
			Arg:     p.Arg,
			Message: "FFI003: unsafe.Pointer is converted to uintptr outside the purego.SyscallN call expression, so the object it points to is not kept alive for the call; convert inside the call",
		})
	}
	return out
}

func callee(s model.CallSite) string {
	switch {
	case s.Binding != nil:
		return s.Binding.Var.Name() + " (" + s.Kind.String() + ")"
	case s.Callee != nil:
		return s.Callee.Name() + " (" + s.Kind.String() + ")"
	}
	return s.Kind.String()
}
