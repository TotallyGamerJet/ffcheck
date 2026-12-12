package app

import "crosspkg/lib"

func use() uintptr {
	d := &lib.Desc{Title: &[8]byte{'g'}}
	return lib.Len(d) // want `FFI001: argument 1 .* through Len`
}

func flat() uintptr {
	return lib.Len(&lib.Desc{})
}

func keep() {
	x := new(int)
	lib.Keep(x) // want `FFI002: argument 1 passes a Go pointer to Keep`
}
