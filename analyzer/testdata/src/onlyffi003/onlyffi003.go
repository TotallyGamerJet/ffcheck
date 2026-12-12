package onlyffi003

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

type desc struct{ title *[8]byte }

func run(fn uintptr) {
	d := &desc{title: &[8]byte{'g'}}
	purego.SyscallN(fn, uintptr(unsafe.Pointer(d)))
	p := uintptr(unsafe.Pointer(d)) // want `FFI003`
	purego.SyscallN(fn, p)
}
