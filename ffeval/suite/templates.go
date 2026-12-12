package suite

import (
	"fmt"
	"go/format"
	"sort"
	"strings"
	"unicode"
)

// marker tags the expected line until strip removes it.
const marker = "//@target"

// renamed is used by the RenameIdentifiers rewrite.
var renamed = map[string]string{
	"desc": "record", "title": "label", "ctx": "session", "id": "key", "obj": "item", "x": "val",
	"holder": "box", "v": "ref", "strlen": "nativeLen", "setCallback": "registerHook",
	"send": "forward", "invoke": "dispatch", "t": "buf", "d": "rec", "c": "sess", "h": "bx",
	"vs": "refs", "u": "addr", "pin": "pinner", "sym": "symAddr", "handle": "libHandle",
	"n": "size", "tag": "marker", "Run": "Execute", "fn": "proc",
}

type builder struct {
	c         Cell
	violating bool
	tr        Transform
	main      []string // body of Run
	top       []string // declarations of the main file
	lib       []string // declarations of the helper package
	imports   map[string]bool
	libImport map[string]bool
}

func (b *builder) r(name string) string {
	if b.tr == RenameIdentifiers {
		return renamed[name]
	}
	return name
}

func (b *builder) x(name string) string {
	s := []rune(b.r(name))
	s[0] = unicode.ToUpper(s[0])
	return string(s)
}

func (b *builder) cross() bool { return b.c.Flow == CrossPackage }

func (b *builder) typeName() string {
	base := map[string]string{"FFI001": "desc", "FFI002": "ctx", "FFI003": "obj"}[b.c.Rule]
	if b.cross() {
		return "lib." + b.x(base)
	}
	return b.r(base)
}

func (b *builder) alloc() string {
	switch b.c.Rule {
	case "FFI001":
		if b.cross() {
			return fmt.Sprintf("&%s{%s: %s}", b.typeName(), b.x("title"), b.r("t"))
		}
		return fmt.Sprintf("&%s{%s: %s}", b.typeName(), b.r("title"), b.r("t"))
	case "FFI002":
		if b.cross() {
			return fmt.Sprintf("&%s{%s: 1}", b.typeName(), b.x("id"))
		}
		return fmt.Sprintf("&%s{%s: 1}", b.typeName(), b.r("id"))
	}
	if b.cross() {
		return fmt.Sprintf("&%s{%s: 1}", b.typeName(), b.x("x"))
	}
	return fmt.Sprintf("&%s{%s: 1}", b.typeName(), b.r("x"))
}

func (b *builder) typeDecls(exported bool) []string {
	name := func(s string) string {
		if exported {
			return b.x(s)
		}
		return b.r(s)
	}
	switch b.c.Rule {
	case "FFI001":
		return []string{fmt.Sprintf("type %s struct{ %s *[8]byte }", name("desc"), name("title"))}
	case "FFI002":
		return []string{fmt.Sprintf("type %s struct{ %s int }", name("ctx"), name("id"))}
	}
	return []string{fmt.Sprintf("type %s struct{ %s int }", name("obj"), name("x"))}
}

func (b *builder) binding(exported bool) []string {
	if b.c.Entry == "SyscallN" {
		return nil
	}
	name := func(s string) string {
		if exported {
			return b.x(s)
		}
		return b.r(s)
	}
	var out []string
	var fname string
	switch b.c.Rule {
	case "FFI001":
		fname = b.r("strlen")
		out = append(out, fmt.Sprintf("var %s func(*%s) uintptr", fname, name("desc")))
	case "FFI002":
		fname = b.r("setCallback")
		out = append(out, "//ffcheck:retains", fmt.Sprintf("var %s func(*%s)", fname, name("ctx")))
	}
	if b.c.Entry == "RegisterFunc" {
		out = append(out, fmt.Sprintf("var %s uintptr", b.r("sym")), "",
			fmt.Sprintf("func init() { purego.RegisterFunc(&%s, %s) }", fname, b.r("sym")))
	} else {
		out = append(out, fmt.Sprintf("var %s uintptr", b.r("handle")), "",
			fmt.Sprintf("func init() { purego.RegisterLibFunc(&%s, %s, %q) }", fname, b.r("handle"), "native_call"))
	}
	return out
}

// nativeCall passes q to native code; mark tags the native call as the expected line.
func (b *builder) nativeCall(q string, mark bool) []string {
	m := ""
	if mark {
		m = " " + marker
	}
	fn := b.r("fn")
	switch b.c.Rule {
	case "FFI001":
		if b.c.Entry == "SyscallN" {
			return []string{fmt.Sprintf("purego.SyscallN(%s, uintptr(unsafe.Pointer(%s)))%s", fn, q, m)}
		}
		return []string{fmt.Sprintf("%s(%s)%s", b.r("strlen"), q, m)}
	case "FFI002":
		return []string{fmt.Sprintf("%s(%s)%s", b.r("setCallback"), q, m)}
	}
	// FFI003: the defined location is the conversion.
	if b.violating {
		return []string{
			fmt.Sprintf("%s := uintptr(unsafe.Pointer(%s)) %s", b.r("u"), q, marker),
			fmt.Sprintf("purego.SyscallN(%s, %s)", fn, b.r("u")),
		}
	}
	return []string{fmt.Sprintf("purego.SyscallN(%s, uintptr(unsafe.Pointer(%s))) %s", fn, q, marker)}
}

func (b *builder) markCall() bool { return b.c.Rule != "FFI003" }

func needs(set map[string]bool, lines []string) {
	for _, l := range lines {
		if strings.Contains(l, "unsafe.") {
			set["unsafe"] = true
		}
		if strings.Contains(l, "runtime.") || strings.Contains(l, "Pinner") {
			set["runtime"] = true
		}
		if strings.Contains(l, "purego.") {
			set["github.com/ebitengine/purego"] = true
		}
	}
}

func build(c Cell, violating bool, tr Transform, split SplitKind) Program {
	b := &builder{c: c, violating: violating, tr: tr, imports: map[string]bool{}, libImport: map[string]bool{}}
	flow := c.Flow
	if tr == InlineHelper {
		flow = LocalVariable // the helper's body now runs in Run
	}
	fn, typ := b.r("fn"), b.typeName()

	var setup []string
	if c.Rule == "FFI001" {
		setup = append(setup, fmt.Sprintf("%s := &[8]byte{'g'}", b.r("t")))
		if !violating {
			setup = append(setup,
				fmt.Sprintf("var %s runtime.Pinner", b.r("pin")),
				fmt.Sprintf("%s.Pin(%s)", b.r("pin"), b.r("t")),
				fmt.Sprintf("defer %s.Unpin()", b.r("pin")))
		}
	}
	a := b.alloc()
	var p string
	switch flow {
	case Direct:
		p = a
		if c.Rule == "FFI002" && !violating { // a keep-alive needs a name
			setup = append(setup, fmt.Sprintf("%s := %s", b.r("c"), a))
			p = b.r("c")
		}
	case LocalVariable, HelperFunction, CrossPackage:
		setup = append(setup, fmt.Sprintf("%s := %s", b.r("d"), a))
		p = b.r("d")
	case StructField:
		setup = append(setup, fmt.Sprintf("%s := %s{%s: %s}", b.r("h"), b.r("holder"), b.r("v"), a))
		p = b.r("h") + "." + b.r("v")
		b.top = append(b.top, fmt.Sprintf("type %s struct{ %s *%s }", b.r("holder"), b.r("v"), typ))
	}
	if tr == StoreInSliceElement {
		setup = append(setup, fmt.Sprintf("%s := []*%s{%s}", b.r("vs"), typ, p))
		p = b.r("vs") + "[0]"
	}

	var call []string
	switch {
	case flow == HelperFunction:
		call = []string{fmt.Sprintf("%s(%s, %s) %s", b.r("send"), fn, p, markIf(b.markCall()))}
		b.top = append(b.top, helper(b.r("send"), fn, b.r("d"), typ, b.nativeCall(b.r("d"), false))...)
	case flow == CrossPackage:
		call = []string{fmt.Sprintf("lib.%s(%s, %s) %s", b.x("send"), fn, p, markIf(b.markCall()))}
		b.lib = append(b.lib, b.typeDecls(true)...)
		b.lib = append(b.lib, "")
		b.lib = append(b.lib, b.binding(true)...)
		b.lib = append(b.lib, "")
		b.lib = append(b.lib, helper(b.x("send"), fn, b.r("d"), b.x(map[string]string{"FFI001": "desc", "FFI002": "ctx", "FFI003": "obj"}[c.Rule]), b.nativeCall(b.r("d"), false))...)
		needs(b.libImport, b.lib)
	case tr == ExtractHelper:
		if c.Rule == "FFI003" && violating {
			// The conversion stays in Run; the helper receives the uintptr.
			nc := b.nativeCall(p, false)
			call = []string{nc[0], fmt.Sprintf("%s(%s, %s)", b.r("invoke"), fn, b.r("u"))}
			b.top = append(b.top, fmt.Sprintf("func %s(%s, %s uintptr) {", b.r("invoke"), fn, b.r("u")),
				fmt.Sprintf("purego.SyscallN(%s, %s)", fn, b.r("u")), "}")
		} else {
			call = []string{fmt.Sprintf("%s(%s, %s) %s", b.r("invoke"), fn, p, markIf(b.markCall()))}
			b.top = append(b.top, helper(b.r("invoke"), fn, b.r("d"), typ, b.nativeCall(b.r("d"), false))...)
		}
	default:
		call = b.nativeCall(p, b.markCall())
	}
	if tr == WrapInClosure {
		// For FFI003 wrap the SyscallN call, not the conversion.
		last := call[len(call)-1]
		call = append(call[:len(call)-1:len(call)-1], "func() {", last, "}()")
	}
	if c.Rule == "FFI002" && !violating {
		call = append(call, fmt.Sprintf("runtime.KeepAlive(%s)", p))
	}

	size := fmt.Sprintf("%s := len(%s)", b.r("n"), b.r("tag"))
	body := append([]string{size}, setup...)
	if tr == ReorderStatements {
		body = setup
	}
	body = append(body, call...)
	if tr == ReorderStatements {
		body = append(body, size)
	}
	body = append(body, "return "+b.r("n"))

	decls := []string{fmt.Sprintf("const %s = %q", b.r("tag"), "seeded")}
	if !b.cross() {
		decls = append(decls, b.typeDecls(false)...)
		decls = append(decls, b.binding(false)...)
	}
	decls = append(decls, b.top...)
	runDecl := append([]string{fmt.Sprintf("func %s(%s uintptr) int {", b.r("Run"), fn)}, body...)
	runDecl = append(runDecl, "}")
	needs(b.imports, decls)
	needs(b.imports, runDecl)

	id := strings.ToLower(c.String())
	if violating {
		id += "-v"
	} else {
		id += "-c"
	}
	if tr != None {
		id += "-" + tr.String()
	}
	p0 := Program{ID: id, Cell: c, Violating: violating, Split: split, Rewrite: tr, Files: map[string]string{}}
	var imps []string
	for k := range b.imports {
		imps = append(imps, fmt.Sprintf("%q", k))
	}
	if b.cross() {
		imps = append(imps, fmt.Sprintf("%q", "seeded/"+p0.Dir()+"/lib"))
	}
	mainSrc := file("seeded", imps, append(decls, runDecl...))
	p0.Files["p.go"] = mainSrc
	if b.cross() {
		var limps []string
		for k := range b.libImport {
			limps = append(limps, fmt.Sprintf("%q", k))
		}
		p0.Files["lib/lib.go"] = file("lib", limps, b.lib)
	}
	for name, src := range p0.Files {
		clean, line := strip(src)
		p0.Files[name] = clean
		if line > 0 {
			p0.ExpectedFile, p0.ExpectedLine = name, line
		}
	}
	return p0
}

func markIf(ok bool) string {
	if ok {
		return marker
	}
	return ""
}

func helper(name, fn, param, typ string, body []string) []string {
	out := []string{fmt.Sprintf("func %s(%s uintptr, %s *%s) {", name, fn, param, typ)}
	out = append(out, body...)
	return append(out, "}")
}

func file(pkg string, imports []string, decls []string) string {
	sort.Strings(imports)
	var sb strings.Builder
	fmt.Fprintf(&sb, "// Code generated by ffeval. DO NOT EDIT.\n\npackage %s\n\n", pkg)
	if len(imports) > 0 {
		sb.WriteString("import (\n")
		for _, i := range imports {
			sb.WriteString(i + "\n")
		}
		sb.WriteString(")\n\n")
	}
	for _, d := range decls {
		sb.WriteString(d + "\n")
	}
	src, err := format.Source([]byte(sb.String()))
	if err != nil {
		panic(fmt.Sprintf("template produced invalid Go: %v\n%s", err, sb.String()))
	}
	return string(src)
}

// strip removes the marker and returns the 1-based line it was on, or 0.
func strip(src string) (string, int) {
	lines := strings.Split(src, "\n")
	at := 0
	for i, l := range lines {
		if j := strings.Index(l, marker); j >= 0 {
			lines[i] = strings.TrimRight(l[:j], " \t")
			at = i + 1
		}
	}
	return strings.Join(lines, "\n"), at
}
