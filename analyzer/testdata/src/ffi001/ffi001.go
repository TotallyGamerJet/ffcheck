package ffi001

import (
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

type desc struct{ title *[8]byte }

type flat struct{ a, b int }

var strlen func(*desc) uintptr

var sum func([]*int) int

func init() {
	purego.RegisterFunc(&strlen, 0)
	purego.RegisterFunc(&sum, 0)
}

func nested() {
	d := &desc{title: &[8]byte{'g'}}
	strlen(d) // want `FFI001: argument 1 passes Go memory that contains an unpinned Go pointer \(\.title\) to native code through strlen`
}

func nestedSyscall(fn uintptr) {
	d := &desc{title: &[8]byte{'g'}}
	purego.SyscallN(fn, uintptr(unsafe.Pointer(d))) // want `FFI001: argument 2`
}

func pinned() {
	d := &desc{title: &[8]byte{'g'}}
	var p runtime.Pinner
	p.Pin(d.title)
	defer p.Unpin()
	strlen(d)
}

func pinnedTooLate() {
	d := &desc{title: &[8]byte{'g'}}
	strlen(d) // want `FFI001`
	var p runtime.Pinner
	p.Pin(d.title)
	p.Unpin()
}

func flatMemory(fn uintptr) {
	f := &flat{1, 2}
	purego.SyscallN(fn, uintptr(unsafe.Pointer(f)))
}

func zeroField() {
	d := &desc{}
	strlen(d)
}

func slicePtrs() {
	a := new(int)
	s := []*int{a}
	sum(s) // want `FFI001: argument 1 passes Go memory that contains an unpinned Go pointer \(\[0\]\)`
}

func wrap(d *desc) uintptr { // want wrap:`PassesToNative\(0\)`
	return strlen(d)
}

func wrapTwice(d *desc) uintptr { // want wrapTwice:`PassesToNative\(0\)`
	return wrap(d)
}

func callsWrap() {
	d := &desc{title: &[8]byte{'g'}}
	wrapTwice(d) // want `FFI001: argument 1 .* through wrapTwice`
}

func unknownOrigin(get func() *desc) {
	strlen(get())
}

type holder struct{ d *desc }

func fieldCopy() {
	h := holder{d: &desc{title: &[8]byte{'g'}}}
	strlen(h.d) // want `FFI001: argument 1 passes Go memory that contains an unpinned Go pointer \(\.title\)`
}

func fieldCopyPinned() {
	t := &[8]byte{'g'}
	var p runtime.Pinner
	p.Pin(t)
	defer p.Unpin()
	h := holder{d: &desc{title: t}}
	strlen(h.d)
}
