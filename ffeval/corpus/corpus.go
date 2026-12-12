// Package corpus samples public modules that import purego.
package corpus

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/module"
)

// ImportedByURL lists the packages that import purego.
const ImportedByURL = "https://pkg.go.dev/github.com/ebitengine/purego?tab=importedby"

// PuregoModule is excluded from the frame.
const PuregoModule = "github.com/ebitengine/purego"

// Frame is the dated sampling frame.
type Frame struct {
	Retrieved time.Time         `json:"retrieved"`
	Packages  []string          `json:"packages"`
	ModuleOf  map[string]string `json:"module_of"` // "" if unresolved
	Modules   []string          `json:"modules"`
}

var pkgLink = regexp.MustCompile(`<a class="u-breakWord" href="/([^"?#]+)"`)

// ParseImportedBy returns the package paths listed on the imported-by page.
func ParseImportedBy(html string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range pkgLink.FindAllStringSubmatch(html, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

// Fetch downloads the imported-by page with curl.
func Fetch() (string, error) {
	out, err := exec.Command("curl", "-sS", "--fail", "--max-time", "120", "-A", "ffeval research harness", ImportedByURL).Output()
	if err != nil {
		return "", fmt.Errorf("%s: %v", ImportedByURL, err)
	}
	return string(out), nil
}

// Resolver maps packages to modules by querying the proxy, longest prefix first.
type Resolver struct {
	Proxy string
	mu    sync.Mutex
	known map[string]bool
}

func (r *Resolver) isModule(path string) bool {
	r.mu.Lock()
	if v, ok := r.known[path]; ok {
		r.mu.Unlock()
		return v
	}
	r.mu.Unlock()
	esc, err := module.EscapePath(path)
	ok := false
	if err == nil {
		for attempt := 0; attempt < 3; attempt++ {
			out, err := exec.Command("curl", "-s", "-o", "/dev/null", "-w", "%{http_code}", "--max-time", "30",
				r.Proxy+"/"+esc+"/@latest").Output()
			code := strings.TrimSpace(string(out))
			if err != nil || code == "429" || strings.HasPrefix(code, "5") || code == "000" {
				time.Sleep(2 * time.Second)
				continue
			}
			ok = code == "200"
			break
		}
	}
	r.mu.Lock()
	if r.known == nil {
		r.known = map[string]bool{}
	}
	r.known[path] = ok
	r.mu.Unlock()
	return ok
}

// Module returns the module path that provides pkg, or "" if none resolves.
func (r *Resolver) Module(pkg string) string {
	parts := strings.Split(pkg, "/")
	for i := len(parts); i >= 1; i-- {
		p := strings.Join(parts[:i], "/")
		if i == 1 && !strings.Contains(p, ".") {
			break
		}
		if r.isModule(p) {
			return p
		}
	}
	return ""
}

// BuildFrame resolves every package and returns the frame.
func BuildFrame(pkgs []string, retrieved time.Time, r *Resolver, workers int) Frame {
	f := Frame{Retrieved: retrieved, Packages: pkgs, ModuleOf: make(map[string]string, len(pkgs))}
	var mu sync.Mutex
	work := make(chan string)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range work {
				m := r.Module(p)
				mu.Lock()
				f.ModuleOf[p] = m
				mu.Unlock()
			}
		}()
	}
	for _, p := range pkgs {
		work <- p
	}
	close(work)
	wg.Wait()
	seen := map[string]bool{}
	for _, m := range f.ModuleOf {
		if m != "" && m != PuregoModule && !seen[m] {
			seen[m] = true
			f.Modules = append(f.Modules, m)
		}
	}
	sort.Strings(f.Modules)
	return f
}

// Shuffled returns the frame's modules in the order of a seeded shuffle.
func Shuffled(modules []string, seed int64) []string {
	out := append([]string(nil), modules...)
	rng := rand.New(rand.NewPCG(uint64(seed), 5))
	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// ModuleStatus is the outcome of checking one module.
type ModuleStatus string

const (
	Included      ModuleStatus = "included"
	DownloadError ModuleStatus = "download_failed"
	NoPuregoCall  ModuleStatus = "no_purego_call"
	BuildFailed   ModuleStatus = "build_failed"
)

// Module is one module of the walk.
type Module struct {
	Path     string       `json:"path"`
	Version  string       `json:"version,omitempty"`
	Status   ModuleStatus `json:"status"`
	Reason   string       `json:"reason,omitempty"`
	Target   string       `json:"target,omitempty"` // GOOS/GOARCH
	Packages []string     `json:"packages,omitempty"`
	Dir      string       `json:"dir,omitempty"`
}

// Save writes v as indented JSON.
func Save(w io.Writer, v any) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

// EscapeQuery is url.QueryEscape.
func EscapeQuery(s string) string { return url.QueryEscape(s) }
