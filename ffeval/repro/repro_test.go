//go:build ffcheck

// Each test passes one flagged argument pattern to a getpid binding made with
// ffcheckrt and logs whether the runtime check reports a violation.
package repro

import (
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/TotallyGamerJet/ffcheck/ffcheckrt"
)

func getpid(t *testing.T) uintptr {
	t.Helper()
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := purego.Dlsym(lib, "getpid")
	if err != nil {
		t.Fatal(err)
	}
	return fn
}

func check(t *testing.T, fptr any, call func()) {
	t.Helper()
	ffcheckrt.RegisterFunc(fptr, getpid(t))
	h := &ffcheckrt.RecordingHandler{}
	ffcheckrt.SetHandler(h)
	defer ffcheckrt.SetHandler(nil)
	call()
	if h.Len() > 0 {
		t.Logf("RESULT %s violation=true cause=%q", t.Name(), h.Violations[0].Error())
		return
	}
	t.Logf("RESULT %s violation=false", t.Name())
}

// ffiType mirrors the descriptor type of the libffi wrapper.
type ffiType struct {
	Size      uint64
	Alignment uint16
	Type      uint16
	Elements  **ffiType
}

var (
	typeSint32  = ffiType{Size: 4, Alignment: 4, Type: 10}
	typePointer = ffiType{Size: 8, Alignment: 8, Type: 14}
	typeFloat   = ffiType{Size: 4, Alignment: 4, Type: 2}
	typeStruct  = newType(&typeFloat, &typeFloat)
)

func newType(elems ...*ffiType) ffiType {
	es := append(elems, nil)
	return ffiType{Type: 13, Elements: &es[0]}
}

// PrepCif with a type slice pointing to package-level descriptors.
func TestPrepCifGlobalDescriptors(t *testing.T) {
	var f func(aTypes **ffiType) int32
	check(t, &f, func() {
		aTypes := []*ffiType{&typePointer, &typeStruct, &typeSint32}
		f(&aTypes[0])
	})
}

// Call with a value slice holding addresses of parameters.
func TestCallParameterAddresses(t *testing.T) {
	var f func(aValues *unsafe.Pointer) int32
	ffiBatchInit := func(nTokens, embd, nSeqMax int32) {
		aValues := []unsafe.Pointer{
			unsafe.Pointer(&nTokens),
			unsafe.Pointer(&embd),
			unsafe.Pointer(&nSeqMax),
		}
		f(&aValues[0])
	}
	check(t, &f, func() { ffiBatchInit(512, 0, 1) })
}

// Call with a native handle and the address of a local.
func TestCallHandleAndLocal(t *testing.T) {
	var f func(aValues *unsafe.Pointer) int32
	getPageSizeAt := func(book uintptr, index int) {
		nIndex := uint16(index)
		args := []unsafe.Pointer{
			*(*unsafe.Pointer)(unsafe.Pointer(&book)), // unsafe.Pointer(book)
			unsafe.Pointer(&nIndex),
		}
		f(&args[0])
	}
	check(t, &f, func() { getPageSizeAt(0, 3) })
}

// An out-parameter holding new() of an empty struct.
func TestEmptyStructOutParam(t *testing.T) {
	type heifImageHandle struct{}
	var f func(ctx uintptr, handle **heifImageHandle) int32
	check(t, &f, func() {
		handle := new(heifImageHandle)
		f(0, &handle)
	})
}

// The address of a uintptr field in a struct that holds Go pointers.
func TestFieldAddress(t *testing.T) {
	type audioQueueBuffer struct{ data uintptr }
	type aqDevice struct {
		q    uintptr
		free chan *audioQueueBuffer
		bufs []*audioQueueBuffer
		m    map[int]int
	}
	var f func(out *uintptr) int32
	check(t, &f, func() {
		d := &aqDevice{
			free: make(chan *audioQueueBuffer, 2),
			bufs: make([]*audioQueueBuffer, 0, 2),
			m:    map[int]int{1: 1},
		}
		f(&d.q)
	})
}

// The address of a variable holding a channel.
func TestChannelAddress(t *testing.T) {
	var f func(session uintptr, data *byte, n int, cb, complete uintptr, done *chan struct{}) uintptr
	check(t, &f, func() {
		done := make(chan struct{})
		f(0, nil, 0, 0, 0, &done)
	})
}

// For &s.f cgo passes true so only the field is checked; ffcheckrt passes nil.
//
//go:linkname cgoCheckPointer runtime.cgoCheckPointer
func cgoCheckPointer(ptr any, arg any)

// The field-address pattern checked the way cgo checks &d.q.
func TestFieldAddressAsCgoChecksIt(t *testing.T) {
	type audioQueueBuffer struct{ data uintptr }
	type aqDevice struct {
		q    uintptr
		free chan *audioQueueBuffer
		bufs []*audioQueueBuffer
	}
	d := &aqDevice{free: make(chan *audioQueueBuffer, 2), bufs: make([]*audioQueueBuffer, 0, 2)}
	run := func(arg any) (cause any) {
		defer func() { cause = recover() }()
		cgoCheckPointer(&d.q, arg)
		return nil
	}
	whole, field := run(nil), run(true)
	t.Logf("RESULT %s/whole-allocation violation=%v", t.Name(), whole != nil)
	t.Logf("RESULT %s/field-only violation=%v", t.Name(), field != nil)
}
