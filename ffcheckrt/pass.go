//go:build !ffcheck

package ffcheckrt

import "github.com/ebitengine/purego"

// RegisterLibFunc calls purego.RegisterLibFunc.
func RegisterLibFunc(fptr any, handle uintptr, name string) {
	purego.RegisterLibFunc(fptr, handle, name)
}

// RegisterFunc calls purego.RegisterFunc.
func RegisterFunc(fptr any, cfn uintptr) { purego.RegisterFunc(fptr, cfn) }

// SetHandler has no effect without the ffcheck build tag.
func SetHandler(h ViolationHandler) {}
