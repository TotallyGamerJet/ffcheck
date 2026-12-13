package corpus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Targets are tried in order.
var Targets = []string{"darwin/arm64", "linux/amd64", "windows/amd64"}

var puregoCall = regexp.MustCompile(`\b\w+\.(SyscallN|RegisterFunc|RegisterLibFunc)\(`)

// Checker downloads and builds modules in isolated caches without running them.
type Checker struct {
	Work     string
	ModCache string // isolated GOMODCACHE
	GoCache  string // isolated GOCACHE
}

// Env is the environment for go commands on a module for target.
func (c *Checker) Env(target string) []string {
	goos, goarch, _ := strings.Cut(target, "/")
	return append(os.Environ(), "GOMODCACHE="+c.ModCache, "GOCACHE="+c.GoCache, "GOFLAGS=-mod=mod",
		"CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch, "GOTOOLCHAIN=local", "GOWORK=off")
}

func (c *Checker) env(target string) []string { return c.Env(target) }

// CacheGB is the size of the isolated module and build caches in gigabytes.
func (c *Checker) CacheGB() float64 {
	var total int64
	for _, d := range []string{c.ModCache, c.GoCache} {
		filepath.Walk(d, func(_ string, fi os.FileInfo, err error) error {
			if err == nil && fi.Mode().IsRegular() {
				total += fi.Size()
			}
			return nil
		})
	}
	return float64(total) / (1 << 30)
}

// Clear empties the isolated caches.
func (c *Checker) Clear() error {
	cmd := exec.Command("go", "clean", "-modcache", "-cache")
	cmd.Env, cmd.Dir = c.Env("darwin/arm64"), c.Work
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go clean: %v: %s", err, out)
	}
	return nil
}

// Check downloads the latest version of path and decides whether to include it.
func (c *Checker) Check(path string) Module {
	m := Module{Path: path}
	cmd := exec.Command("go", "mod", "download", "-json", path+"@latest")
	cmd.Env = c.env("darwin/arm64")
	cmd.Dir = c.Work
	out, err := cmd.Output()
	var info struct{ Version, Dir, Error string }
	json.Unmarshal(out, &info)
	if err != nil || info.Dir == "" {
		m.Status, m.Reason = DownloadError, firstLine(info.Error, err)
		return m
	}
	m.Version = info.Version
	m.Dir = filepath.Join(c.Work, strings.ReplaceAll(path, "/", "_")+"@"+info.Version)
	if err := copyTree(info.Dir, m.Dir); err != nil {
		m.Status, m.Reason = DownloadError, err.Error()
		return m
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "go.mod")); err != nil {
		// A module without go.mod gets a minimal one so it can be listed.
		os.WriteFile(filepath.Join(m.Dir, "go.mod"), []byte("module "+path+"\n\ngo 1.21\n"), 0o644)
	}
	sawCall := false
	var lastErr string
	for _, target := range Targets {
		pkgs, err := c.callingPackages(m.Dir, target)
		if err != nil {
			lastErr = err.Error()
			continue
		}
		if len(pkgs) == 0 {
			continue
		}
		sawCall = true
		var ok []string
		for _, p := range pkgs {
			b := exec.Command("go", "build", "-o", os.DevNull, p)
			b.Env, b.Dir = c.env(target), m.Dir
			if out, err := b.CombinedOutput(); err != nil {
				lastErr = firstLine(string(out), err)
				continue
			}
			ok = append(ok, p)
		}
		if len(ok) > 0 {
			m.Status, m.Target, m.Packages = Included, target, ok
			return m
		}
	}
	if !sawCall {
		m.Status, m.Reason = NoPuregoCall, lastErr
		return m
	}
	m.Status, m.Reason = BuildFailed, lastErr
	return m
}

func (c *Checker) callingPackages(dir, target string) ([]string, error) {
	cmd := exec.Command("go", "list", "-e", "-json=ImportPath,Dir,GoFiles,Imports,Module", "./...")
	cmd.Env, cmd.Dir = c.env(target), dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	var pkgs []string
	for dec.More() {
		var p struct {
			ImportPath, Dir  string
			GoFiles, Imports []string
		}
		if err := dec.Decode(&p); err != nil {
			return nil, err
		}
		if !contains(p.Imports, PuregoModule) {
			continue
		}
		for _, f := range p.GoFiles {
			src, err := os.ReadFile(filepath.Join(p.Dir, f))
			if err == nil && puregoCall.Match(src) && bytes.Contains(src, []byte(`"`+PuregoModule+`"`)) {
				pkgs = append(pkgs, p.ImportPath)
				break
			}
		}
	}
	return pkgs, nil
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func firstLine(s string, err error) string {
	s = strings.TrimSpace(s)
	if s == "" && err != nil {
		s = err.Error()
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if fi.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(t, b, 0o644)
	})
}
