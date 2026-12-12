# ffcheck

Static and runtime checks for pointer passing at purego call sites.

## Rules

| ID | Violation |
| --- | --- |
| FFI001 | Go memory holding unpinned Go pointers passed to native code |
| FFI002 | Pointer passed to a `//ffcheck:retains` binding without `runtime.Pinner` or `runtime.KeepAlive` |
| FFI003 | `unsafe.Pointer` to `uintptr` conversion outside the `purego.SyscallN` call |

## Usage

```
go build -o bin/ffcheck ./cmd/ffcheck
go vet -vettool=$PWD/bin/ffcheck ./...
bin/ffcheck -fix ./...
bin/ffcheck -format=sarif ./... > out.sarif
```

Mark bindings whose native code keeps a pointer:

```go
//ffcheck:retains
var setCallback func(p *int)
```

## Runtime checker

Use `ffcheckrt.RegisterFunc` and `ffcheckrt.RegisterLibFunc` in place of the
purego functions and test with `-tags ffcheck`. Without the tag they call
purego directly.

## Evaluation

```
go build -o bin/ffeval ./cmd/ffeval
bin/ffeval hash
bin/ffeval suite -set dev -out /tmp/dev
bin/ffeval rq1 -suite /tmp/dev -out /tmp/dev-out -ffcheck $PWD/bin/ffcheck -gosec $(which gosec)
```

`HELDOUT.sha256` holds the held-out hashes recorded at tag `rules-freeze`.

## Limitations

- `uintptr` parameters of wrapper functions are not followed for FFI003.
- Bindings registered through a pointer to a function variable are not recognized.
- Values boxed in interfaces are not traced.
- Pins and keep-alives count only in the calling function.
- The runtime checker does not cover `purego.SyscallN`.
