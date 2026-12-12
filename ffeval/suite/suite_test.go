package suite

import (
	"os/exec"
	"strings"
	"testing"
)

const testSeed = 690

func TestCellsAndPairs(t *testing.T) {
	g := &Generator{Seed: testSeed}
	ps := g.Generate(Cells())
	if len(Cells()) != 30 || len(ps) != 60 {
		t.Fatalf("got %d cells and %d programs, want 30 and 60", len(Cells()), len(ps))
	}
	for _, p := range ps {
		if p.ExpectedLine == 0 {
			t.Errorf("%s has no defined location", p.ID)
		}
	}
}

func TestSplitIsStratifiedAndDeterministic(t *testing.T) {
	g := &Generator{Seed: testSeed}
	dev, held := g.Split(g.Generate(Cells()))
	if len(dev) != 40 || len(held) != 20 {
		t.Fatalf("got %d dev and %d held-out programs, want 40 and 20", len(dev), len(held))
	}
	inDev, inHeld := map[string]int{}, map[string]int{}
	for _, p := range dev {
		inDev[p.Cell.Combo()]++
	}
	for _, p := range held {
		inHeld[p.Cell.Combo()]++
	}
	for _, c := range Combos {
		k := c[0] + "-" + c[1]
		if inDev[k] == 0 || inHeld[k] == 0 {
			t.Errorf("combination %s is missing from a set (dev %d, held-out %d)", k, inDev[k], inHeld[k])
		}
	}
	_, held2 := (&Generator{Seed: testSeed}).Split(g.Generate(Cells()))
	if HashSet(held) != HashSet(held2) {
		t.Error("the split is not deterministic for a fixed seed")
	}
}

func TestRewritesAreTwoDistinctApplicable(t *testing.T) {
	// Uses development programs so the held-out programs stay unopened.
	g := &Generator{Seed: testSeed}
	dev, _ := g.Split(g.Generate(Cells()))
	rw := g.Rewrites(dev)
	if len(rw) != 2*len(dev) {
		t.Fatalf("got %d rewrites for %d programs", len(rw), len(dev))
	}
	for i := 0; i < len(rw); i += 2 {
		a, b := rw[i], rw[i+1]
		if a.Rewrite == b.Rewrite || !a.Rewrite.Applies(a.Cell.Flow) || !b.Rewrite.Applies(b.Cell.Flow) {
			t.Errorf("bad rewrites %s and %s", a.ID, b.ID)
		}
	}
}

func TestDevProgramsCompile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the suite")
	}
	g := &Generator{Seed: testSeed}
	dev, _ := g.Split(g.Generate(Cells()))
	all := append([]Program(nil), dev...)
	for i := range dev {
		for _, tr := range Transforms {
			if tr.Applies(dev[i].Cell.Flow) {
				all = append(all, g.Rewrite(&dev[i], tr))
			}
		}
	}
	root := t.TempDir()
	if err := Write(root, all); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "vet", "./...")
	cmd.Dir = root
	cmd.Env = append(cmd.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go vet failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
}
