package ffi003

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

type T struct{ x int }

func inCall(fn uintptr, t *T) { // want inCall:`PassesToNative\(1\)`
	purego.SyscallN(fn, uintptr(unsafe.Pointer(t)))
}

func stored(fn uintptr, t *T) { // want stored:`PassesToNative\(1\)`
	p := uintptr(unsafe.Pointer(t)) // want `FFI003: unsafe.Pointer is converted to uintptr outside the purego.SyscallN call expression`
	purego.SyscallN(fn, p)
}

func slice(fn uintptr, t *T) { // want slice:`PassesToNative\(1\)`
	args := []uintptr{uintptr(unsafe.Pointer(t))} // want `FFI003`
	purego.SyscallN(fn, args...)
}

func reused(fn uintptr, t *T) { // want reused:`PassesToNative\(1\)`
	p := uintptr(unsafe.Pointer(t)) // want `FFI003`
	purego.SyscallN(fn, p)
	purego.SyscallN(fn, p)
}

func plain(fn uintptr) {
	purego.SyscallN(fn, 42, 0)
}

func roundTrip(fn uintptr, p uintptr) { // want roundTrip:`PassesToNative\(1\)`
	purego.SyscallN(fn, uintptr(unsafe.Pointer(p)))
}
