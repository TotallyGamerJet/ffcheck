package corpus

import (
	"slices"
	"testing"
)

func TestParseImportedBy(t *testing.T) {
	html := `<li><a class="u-breakWord" href="/a.org/x">a.org/x</a></li>
<li><a class="u-breakWord" href="/b.org/y/z">b.org/y/z</a></li>
<li><a class="u-breakWord" href="/a.org/x">a.org/x</a></li>`
	if got := ParseImportedBy(html); !slices.Equal(got, []string{"a.org/x", "b.org/y/z"}) {
		t.Errorf("got %v", got)
	}
}

func TestShuffledIsDeterministicPermutation(t *testing.T) {
	ms := []string{"a", "b", "c", "d", "e"}
	a, b := Shuffled(ms, 690), Shuffled(ms, 690)
	if !slices.Equal(a, b) {
		t.Error("not deterministic")
	}
	s := slices.Clone(a)
	slices.Sort(s)
	if !slices.Equal(s, ms) {
		t.Error("not a permutation")
	}
}

func TestPuregoCallPattern(t *testing.T) {
	for src, want := range map[string]bool{
		"purego.RegisterLibFunc(&f, h, \"x\")": true,
		"pg.SyscallN(fn, 1)":                   true,
		"purego.Dlopen(\"lib\", 0)":            false,
	} {
		if puregoCall.MatchString(src) != want {
			t.Errorf("%q: got %v", src, !want)
		}
	}
}
