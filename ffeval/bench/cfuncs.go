// Package bench holds the RQ2 microbenchmarks.
package bench

/*
#include <stddef.h>
#include <stdint.h>
int64_t bench_add(int64_t a, int64_t b);
uint64_t bench_sum(const uint8_t *p, size_t n);
struct bench_desc { const uint8_t *title; };
size_t bench_desc_first(const struct bench_desc *d);
typedef int64_t (*bench_cb)(int64_t);
int64_t bench_call(bench_cb cb, int64_t x);
int64_t goIncrement(int64_t x);
*/
import "C"

import "unsafe"

// Desc matches struct bench_desc.
type Desc struct{ Title *byte }

// Impl is one way of calling the four C functions.
type Impl struct {
	Add  func(a, b int64) int64
	Sum  func(p *byte, n uintptr) uint64
	Desc func(d *Desc) uintptr
	Call func(cb uintptr, x int64) int64
}

// Register binds the C functions with a purego-style register function.
func Register(register func(fptr any, cfn uintptr)) Impl {
	var im Impl
	register(&im.Add, uintptr(unsafe.Pointer(C.bench_add)))
	register(&im.Sum, uintptr(unsafe.Pointer(C.bench_sum)))
	register(&im.Desc, uintptr(unsafe.Pointer(C.bench_desc_first)))
	register(&im.Call, uintptr(unsafe.Pointer(C.bench_call)))
	return im
}

// Cgo calls the C functions through cgo. It ignores cb and uses goIncrement.
func Cgo() Impl {
	return Impl{
		Add: func(a, b int64) int64 { return int64(C.bench_add(C.int64_t(a), C.int64_t(b))) },
		Sum: func(p *byte, n uintptr) uint64 {
			return uint64(C.bench_sum((*C.uint8_t)(unsafe.Pointer(p)), C.size_t(n)))
		},
		Desc: func(d *Desc) uintptr {
			return uintptr(C.bench_desc_first((*C.struct_bench_desc)(unsafe.Pointer(d))))
		},
		Call: func(_ uintptr, x int64) int64 {
			return int64(C.bench_call(C.bench_cb(C.goIncrement), C.int64_t(x)))
		},
	}
}

//export goIncrement
func goIncrement(x C.int64_t) C.int64_t { return x + 1 }
