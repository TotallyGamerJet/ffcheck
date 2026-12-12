package ffcheckrt

import (
	"testing"

	"github.com/ebitengine/purego"
)

type flat struct{ a, b int64 }

type nested struct{ s *[64]byte }

type bindings struct {
	flat   func(p *flat, c int32, n uintptr) uintptr
	nested func(p *nested, c int32, n uintptr) uintptr
	ptrs   func(p []*int64, c int32, n uintptr) uintptr
	strlen func(s string) uintptr
}

func load(t testing.TB) *bindings {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	var b bindings
	RegisterLibFunc(&b.flat, lib, "memchr")
	RegisterLibFunc(&b.nested, lib, "memchr")
	RegisterLibFunc(&b.ptrs, lib, "memchr")
	RegisterLibFunc(&b.strlen, lib, "strlen")
	return &b
}

func TestCallsReachNative(t *testing.T) {
	b := load(t)
	if n := b.strlen("ffcheck"); n != 7 {
		t.Errorf("strlen = %d, want 7", n)
	}
	f := &flat{a: 1}
	if r := b.flat(f, 0, 16); r == 0 {
		t.Error("memchr found no zero byte in a flat struct")
	}
}
