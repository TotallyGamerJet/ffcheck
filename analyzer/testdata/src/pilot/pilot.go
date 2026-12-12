// Package pilot is the defect from the feasibility pilot: a nested unpinned Go
// pointer passed through purego in three ways.
package pilot

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

type desc struct{ title *[8]byte }

func run() {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	var strlen func(*desc) uintptr
	purego.RegisterLibFunc(&strlen, lib, "strlen")
	d := &desc{title: &[8]byte{'g', 'o'}}
	_ = strlen(d) // want `FFI001`

	sym, _ := purego.Dlsym(lib, "strlen")
	purego.SyscallN(sym, uintptr(unsafe.Pointer(d))) // want `FFI001`

	p := uintptr(unsafe.Pointer(d)) // want `FFI003`
	purego.SyscallN(sym, p)         // want `FFI001`
}
