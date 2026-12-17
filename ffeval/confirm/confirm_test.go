package confirm

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TotallyGamerJet/ffcheck/ffeval/run"
)

const src = `package p

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

func stored(fn uintptr, t *int) {
	p := uintptr(unsafe.Pointer(t))
	purego.SyscallN(fn, p)
}

func inline(fn uintptr, t *int) {
	purego.SyscallN(fn, uintptr(unsafe.Pointer(t)))
}

func unused(t *int) uintptr {
	p := uintptr(unsafe.Pointer(t))
	return p
}
`

func TestCheckFFI003(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.go")
	os.WriteFile(path, []byte(src), 0o644)
	cases := []struct {
		line int
		want Label
	}{{10, Confirmed}, {15, Refuted}, {19, Unconfirmed}, {3, Refuted}}
	for _, c := range cases {
		if got, why := CheckFFI003(run.Warning{File: path, Line: c.line}); got != c.want {
			t.Errorf("line %d: got %s (%s), want %s", c.line, got, why, c.want)
		}
	}
}
