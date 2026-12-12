package lib

import "github.com/ebitengine/purego"

type Desc struct{ Title *[8]byte }

var strlen func(*Desc) uintptr

func init() { purego.RegisterFunc(&strlen, 0) }

func Len(d *Desc) uintptr { // want Len:`PassesToNative\(0\)`
	return strlen(d)
}

//ffcheck:retains
var setCallback func(p *int)

func init() { purego.RegisterFunc(&setCallback, 0) }

func Keep(p *int) { // want Keep:`PassesToNative\(0\) Retains\(0\)`
	setCallback(p)
}
