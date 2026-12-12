package fixes

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

type desc struct{ title *[8]byte }

var strlen func(*desc) uintptr

//ffcheck:retains
var setCallback func(p *int)

func init() {
	purego.RegisterFunc(&strlen, 0)
	purego.RegisterFunc(&setCallback, 0)
}

func nested() {
	d := &desc{title: &[8]byte{'g'}}
	strlen(d) // want `FFI001`
}

func retained() {
	x := new(int)
	setCallback(x) // want `FFI002`
}

func stored(fn uintptr) {
	var v int
	p := uintptr(unsafe.Pointer(&v)) // want `FFI003`
	purego.SyscallN(fn, p)
}
