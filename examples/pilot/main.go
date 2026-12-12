// Command pilot passes a Go struct that holds an unpinned Go pointer to the C
// strlen function through purego, in the three ways ffcheck reports.
package main

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

type desc struct{ title *[8]byte }

func main() {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	var strlen func(*desc) uintptr
	purego.RegisterLibFunc(&strlen, lib, "strlen")
	d := &desc{title: &[8]byte{'g', 'o'}}
	fmt.Println(strlen(d))

	sym, err := purego.Dlsym(lib, "strlen")
	if err != nil {
		panic(err)
	}
	n, _, _ := purego.SyscallN(sym, uintptr(unsafe.Pointer(d)))
	fmt.Println(n)

	p := uintptr(unsafe.Pointer(d))
	n, _, _ = purego.SyscallN(sym, p)
	fmt.Println(n)
}
