//go:build ffcheck

package ffcheckrt

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func record(t *testing.T) *RecordingHandler {
	h := &RecordingHandler{}
	SetHandler(h)
	t.Cleanup(func() { SetHandler(nil) })
	return h
}

func TestNestedUnpinnedPointer(t *testing.T) {
	b := load(t)
	h := record(t)
	d := &nested{s: new([64]byte)}
	if r := b.nested(d, 0, 8); r != 0 {
		t.Errorf("a failed call returned %d, want 0", r)
	}
	if h.Len() != 1 {
		t.Fatalf("got %d violations, want 1", h.Len())
	}
	v := h.Violations[0]
	if v.RuleID != "FFI001" || v.Binding != "memchr" || v.ArgIndex != 0 {
		t.Errorf("violation = %+v", v)
	}
	if !strings.Contains(v.Error(), "unpinned Go pointer") {
		t.Errorf("Error() = %q, want the runtime's message", v.Error())
	}
}

func TestPinnedPointer(t *testing.T) {
	b := load(t)
	h := record(t)
	d := &nested{s: new([64]byte)}
	var p runtime.Pinner
	p.Pin(d.s)
	defer p.Unpin()
	if r := b.nested(d, 0, 8); r == 0 {
		t.Error("memchr found no zero byte")
	}
	if h.Len() != 0 {
		t.Errorf("got %d violations, want 0: %v", h.Len(), h.Violations[0])
	}
}

func TestNilNestedPointer(t *testing.T) {
	b := load(t)
	h := record(t)
	b.nested(&nested{}, 0, 8)
	if h.Len() != 0 {
		t.Errorf("got %d violations, want 0", h.Len())
	}
}

func TestSliceOfPointers(t *testing.T) {
	b := load(t)
	h := record(t)
	b.ptrs([]*int64{new(int64)}, 0, 8)
	if h.Len() != 1 {
		t.Errorf("got %d violations, want 1", h.Len())
	}
}

func TestDefaultHandlerPanics(t *testing.T) {
	b := load(t)
	defer func() {
		v, ok := recover().(*Violation)
		if !ok || v.RuleID != "FFI001" {
			t.Errorf("recovered %v, want an FFI001 violation", v)
		}
	}()
	b.nested(&nested{s: new([64]byte)}, 0, 8)
	t.Error("call did not panic")
}

func TestOnlyPointerParamsAreChecked(t *testing.T) {
	var fn func(a int, p *flat, s string, f flat, n *nested, xs []byte) uintptr
	typ := reflect.TypeOf(fn)
	var got []int
	for i := range typ.NumIn() {
		if mayHoldPointer(typ.In(i)) {
			got = append(got, i)
		}
	}
	want := []int{1, 4, 5}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("checked parameters = %v, want %v", got, want)
	}
}
