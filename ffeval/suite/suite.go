// Package suite generates the seeded RQ1 programs and their rewrites.
package suite

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FlowVariant is the path a pointer takes from its allocation to the native call.
type FlowVariant int

const (
	Direct         FlowVariant = iota // in the call
	LocalVariable                     // via a local
	StructField                       // via a struct field
	HelperFunction                    // via a helper
	CrossPackage                      // via another package
)

var flowNames = [...]string{"direct", "local", "field", "helper", "crosspkg"}

func (f FlowVariant) String() string { return flowNames[f] }

// Flows lists the five flow variants in order.
var Flows = []FlowVariant{Direct, LocalVariable, StructField, HelperFunction, CrossPackage}

// SplitKind says which part of the suite a program belongs to.
type SplitKind int

const (
	Development SplitKind = iota
	HeldOut
	Rewritten
)

var splitNames = [...]string{"dev", "heldout", "rewritten"}

func (s SplitKind) String() string { return splitNames[s] }

// Transform is a semantics-preserving rewrite applied to a held-out program.
type Transform int

const (
	None Transform = iota
	RenameIdentifiers
	ExtractHelper
	InlineHelper
	ReorderStatements
	WrapInClosure
	StoreInSliceElement
)

var transformNames = [...]string{"none", "rename", "extract", "inline", "reorder", "closure", "slice"}

func (t Transform) String() string { return transformNames[t] }

// Transforms lists the six rewrites.
var Transforms = []Transform{RenameIdentifiers, ExtractHelper, InlineHelper, ReorderStatements, WrapInClosure, StoreInSliceElement}

// Applies reports whether t can rewrite a program with flow f.
func (t Transform) Applies(f FlowVariant) bool {
	switch t {
	case ExtractHelper:
		return f == Direct || f == LocalVariable || f == StructField
	case InlineHelper:
		return f == HelperFunction
	}
	return true
}

// Cell is one combination of rule, entry point, and flow variant.
type Cell struct {
	Rule  string // FFI001, FFI002, or FFI003
	Entry string // SyscallN, RegisterFunc, or RegisterLibFunc
	Flow  FlowVariant
}

// Combo names the rule and entry point of the cell.
func (c Cell) Combo() string { return c.Rule + "-" + c.Entry }

func (c Cell) String() string { return c.Combo() + "-" + c.Flow.String() }

// Combos are the six valid rule and entry point combinations.
var Combos = [][2]string{
	{"FFI001", "SyscallN"}, {"FFI001", "RegisterFunc"}, {"FFI001", "RegisterLibFunc"},
	{"FFI002", "RegisterFunc"}, {"FFI002", "RegisterLibFunc"},
	{"FFI003", "SyscallN"},
}

// Cells returns the 30 cells of the suite.
func Cells() []Cell {
	var cs []Cell
	for _, c := range Combos {
		for _, f := range Flows {
			cs = append(cs, Cell{Rule: c[0], Entry: c[1], Flow: f})
		}
	}
	return cs
}

// Program is one generated Go package, possibly with a helper package.
type Program struct {
	ID        string
	Cell      Cell
	Violating bool
	Split     SplitKind
	Source    *Program  // the held-out program a rewrite came from
	Rewrite   Transform // None unless Split is Rewritten
	Files     map[string]string
	// ExpectedLine is the seeded call or, for FFI003, the conversion.
	ExpectedFile string
	ExpectedLine int
}

// PairID is the ID shared by the violating and correct program of a cell.
func (p Program) PairID() string { return strings.ToLower(p.Cell.String()) }

// Generator builds programs from the templates with a recorded seed.
type Generator struct {
	Seed int64
}

// Generate returns the violating and correct program of every cell.
func (g *Generator) Generate(cells []Cell) []Program {
	var ps []Program
	for _, c := range cells {
		for _, v := range []bool{true, false} {
			ps = append(ps, build(c, v, None, Development))
		}
	}
	return ps
}

// Split draws ten held-out pairs, keeping every combination in both sets.
func (g *Generator) Split(ps []Program) (dev, heldOut []Program) {
	rng := rand.New(rand.NewPCG(uint64(g.Seed), 1))
	combos := make([]string, len(Combos))
	for i, c := range Combos {
		combos[i] = c[0] + "-" + c[1]
	}
	rng.Shuffle(len(combos), func(i, j int) { combos[i], combos[j] = combos[j], combos[i] })
	held := map[string]bool{}
	for i, combo := range combos {
		k := 1
		if i < 4 { // 4 combinations give two pairs and 2 give one: 10 pairs
			k = 2
		}
		flows := append([]FlowVariant(nil), Flows...)
		rng.Shuffle(len(flows), func(a, b int) { flows[a], flows[b] = flows[b], flows[a] })
		for _, f := range flows[:k] {
			held[strings.ToLower(combo+"-"+f.String())] = true
		}
	}
	for _, p := range ps {
		if held[p.PairID()] {
			p.Split = HeldOut
			p = relabel(p)
			heldOut = append(heldOut, p)
		} else {
			dev = append(dev, p)
		}
	}
	return dev, heldOut
}

// Rewrites applies two different transforms to each held-out program.
func (g *Generator) Rewrites(heldOut []Program) []Program {
	rng := rand.New(rand.NewPCG(uint64(g.Seed), 2))
	var out []Program
	for i := range heldOut {
		src := heldOut[i]
		var ok []Transform
		for _, t := range Transforms {
			if t.Applies(src.Cell.Flow) {
				ok = append(ok, t)
			}
		}
		rng.Shuffle(len(ok), func(a, b int) { ok[a], ok[b] = ok[b], ok[a] })
		for _, t := range ok[:2] {
			out = append(out, g.Rewrite(&heldOut[i], t))
		}
	}
	return out
}

// Rewrite applies t to the held-out program src.
func (g *Generator) Rewrite(src *Program, t Transform) Program {
	p := build(src.Cell, src.Violating, t, Rewritten)
	p.Source = src
	return p
}

func relabel(p Program) Program {
	return build(p.Cell, p.Violating, None, p.Split)
}

// HashSet returns the SHA-256 of the programs' IDs, file names, and contents.
func HashSet(ps []Program) string {
	sorted := append([]Program(nil), ps...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	h := sha256.New()
	for _, p := range sorted {
		fmt.Fprintf(h, "%s\x00", p.ID)
		names := make([]string, 0, len(p.Files))
		for n := range p.Files {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(h, "%s\x00%s\x00", n, p.Files[n])
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Write saves the programs under root/<split>/<id> and returns their directories.
func Write(root string, ps []Program) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(GoMod), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "go.sum"), []byte(GoSum), 0o644); err != nil {
		return err
	}
	for _, p := range ps {
		for name, src := range p.Files {
			path := filepath.Join(root, p.Dir(), name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// Dir is the program's directory relative to the suite root.
func (p Program) Dir() string { return filepath.Join(p.Split.String(), p.ID) }

// GoMod and GoSum make the suite one module that depends on purego.
const GoMod = "module seeded\n\ngo 1.26.0\n\nrequire github.com/ebitengine/purego v0.11.1\n"

const GoSum = "github.com/ebitengine/purego v0.11.1 h1:2zpWRSQNVKN4eKsKO9eM1ILDgWfYMY9GwqRmK6XeQ/0=\n" +
	"github.com/ebitengine/purego v0.11.1/go.mod h1:DCHPP08djqhNSoTfImcnHYQRZmd0qhakvrozqaEYhGQ=\n"
