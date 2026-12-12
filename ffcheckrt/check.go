//go:build ffcheck

package ffcheckrt

import (
	"fmt"
	"reflect"
	"sync/atomic"
	_ "unsafe" // for go:linkname

	"github.com/ebitengine/purego"
)

// cgoCheckPointer is the check cgo inserts before passing a pointer to C.
//
//go:linkname cgoCheckPointer runtime.cgoCheckPointer
func cgoCheckPointer(ptr any, arg any)

type handlerBox struct{ h ViolationHandler }

var current atomic.Pointer[handlerBox]

func init() { current.Store(&handlerBox{PanicHandler{}}) }

// SetHandler sets the violation handler. The default panics.
func SetHandler(h ViolationHandler) {
	if h == nil {
		h = PanicHandler{}
	}
	current.Store(&handlerBox{h})
}

// ArgCheck is a parameter of a binding whose type can hold a Go pointer.
type ArgCheck struct {
	Index int
	Kind  reflect.Kind
}

// Binding checks the arguments of a purego-bound function.
type Binding struct {
	Name      string
	Type      reflect.Type
	raw       reflect.Value
	checks    []ArgCheck
	validator *Validator
}

// Validator runs the runtime's cgo pointer check on arguments.
type Validator struct{}

// Validate returns a violation for the first argument that fails the check.
func (va *Validator) Validate(b *Binding, args []reflect.Value) *Violation {
	for _, c := range b.checks {
		if cause := va.checkOne(args[c.Index]); cause != nil {
			return &Violation{RuleID: "FFI001", Binding: b.Name, ArgIndex: c.Index, Cause: cause}
		}
	}
	return nil
}

func (va *Validator) checkOne(v reflect.Value) (cause any) {
	defer func() { cause = recover() }()
	cgoCheckPointer(v.Interface(), nil)
	return nil
}

// Wrap returns a function of the binding's type that checks and then calls.
func (b *Binding) Wrap() reflect.Value { return reflect.MakeFunc(b.Type, b.invoke) }

func (b *Binding) invoke(args []reflect.Value) []reflect.Value {
	if v := b.validator.Validate(b, args); v != nil {
		current.Load().h.Handle(v)
		out := make([]reflect.Value, b.Type.NumOut())
		for i := range out {
			out[i] = reflect.Zero(b.Type.Out(i))
		}
		return out
	}
	return b.raw.Call(args)
}

func wrap(fptr any, name string, reg func(any)) {
	fn := reflect.ValueOf(fptr).Elem()
	raw := reflect.New(fn.Type())
	reg(raw.Interface())
	b := &Binding{Name: name, Type: fn.Type(), raw: raw.Elem(), validator: &Validator{}}
	for i := range fn.Type().NumIn() {
		if t := fn.Type().In(i); mayHoldPointer(t) {
			b.checks = append(b.checks, ArgCheck{i, t.Kind()})
		}
	}
	fn.Set(b.Wrap())
}

func mayHoldPointer(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.UnsafePointer, reflect.Slice, reflect.Interface, reflect.Map, reflect.Chan, reflect.Func:
		return true
	case reflect.Array:
		return t.Len() > 0 && mayHoldPointer(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			if mayHoldPointer(t.Field(i).Type) {
				return true
			}
		}
	}
	return false
}

// RegisterLibFunc is purego.RegisterLibFunc with argument checks.
func RegisterLibFunc(fptr any, handle uintptr, name string) {
	wrap(fptr, name, func(p any) { purego.RegisterLibFunc(p, handle, name) })
}

// RegisterFunc is purego.RegisterFunc with argument checks.
func RegisterFunc(fptr any, cfn uintptr) {
	wrap(fptr, fmt.Sprintf("C function at %#x", cfn), func(p any) { purego.RegisterFunc(p, cfn) })
}
