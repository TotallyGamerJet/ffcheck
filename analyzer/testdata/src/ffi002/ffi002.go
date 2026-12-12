package ffi002

import (
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

//ffcheck:retains
var setCallback func(p *int)

var setContext func(p unsafe.Pointer)

type lib struct {
	//ffcheck:retains
	register func(p *int)
}

func init() {
	purego.RegisterFunc(&setCallback, 0)
	purego.RegisterFunc(&setContext, 0)
}

func bad() {
	x := new(int)
	setCallback(x) // want `FFI002: argument 1 passes a Go pointer to setCallback`
}

func keptAlive() {
	x := new(int)
	setCallback(x)
	runtime.KeepAlive(x)
}

func pinned() {
	x := new(int)
	var p runtime.Pinner
	p.Pin(x)
	setCallback(x)
}

func notRetaining() {
	x := new(int)
	setContext(unsafe.Pointer(x))
}

func (l *lib) load() {
	purego.RegisterFunc(&l.register, 0)
}

func (l *lib) bad() {
	x := new(int)
	l.register(x) // want `FFI002: argument 1 passes a Go pointer to register`
}

func keep(x *int) { // want keep:`PassesToNative\(0\) Retains\(0\)`
	setCallback(x)
}

func viaHelper() {
	x := new(int)
	keep(x) // want `FFI002: argument 1 passes a Go pointer to keep`
}

func viaHelperKeptAlive() {
	x := new(int)
	keep(x)
	runtime.KeepAlive(x)
}
