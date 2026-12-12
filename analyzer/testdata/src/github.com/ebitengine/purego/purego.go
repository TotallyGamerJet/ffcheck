// Package purego is a stub of github.com/ebitengine/purego with the entry
// points ffcheck recognizes. It is only used by the analyzer tests.
package purego

const (
	RTLD_NOW    = 0x2
	RTLD_GLOBAL = 0x8
)

func Dlopen(path string, mode int) (uintptr, error)      { return 0, nil }
func Dlsym(handle uintptr, name string) (uintptr, error) { return 0, nil }

//go:uintptrescapes
func SyscallN(fn uintptr, args ...uintptr) (r1, r2, err uintptr) { return 0, 0, 0 }

func RegisterFunc(fptr any, cfn uintptr)                    {}
func RegisterLibFunc(fptr any, handle uintptr, name string) {}
