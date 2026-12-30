package bazelworkspace_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	bazelworkspace "github.com/albertocavalcante/bazel-workspace-go"
)

type memFS map[string][]byte

func (m memFS) FileExists(p string) bool {
	_, ok := m[filepath.Clean(p)]
	return ok
}

func (m memFS) ReadFile(p string) ([]byte, error) {
	b, ok := m[filepath.Clean(p)]
	if !ok {
		return nil, os.ErrNotExist
	}
	return b, nil
}

func TestFindRepoRootAndPackageDirMemFS(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	fs := memFS{
		filepath.Join(root, "MODULE.bazel"):           []byte(`module(name = "demo")`),
		filepath.Join(root, "pkg", "BUILD.bazel"):     []byte(``),
		filepath.Join(root, "pkg", "sub", "defs.bzl"): []byte(``),
	}

	target := filepath.Join(root, "pkg", "sub", "defs.bzl")
	if got := bazelworkspace.FindRepoRoot(fs, target); got != root {
		t.Fatalf("FindRepoRoot() = %q, want %q", got, root)
	}
	wantPkg := filepath.Join(root, "pkg")
	if got := bazelworkspace.FindPackageDir(fs, root, target); got != wantPkg {
		t.Fatalf("FindPackageDir() = %q, want %q", got, wantPkg)
	}
	if got := bazelworkspace.FindRepoRoot(fs, "relative/defs.bzl"); got != "" {
		t.Fatalf("FindRepoRoot(relative) = %q, want empty", got)
	}
}

func TestLocatorConcurrentAndBounded(t *testing.T) {
	tmp := t.TempDir()
	ws := filepath.Join(tmp, "ws")
	sub := filepath.Join(ws, "a", "b", "c")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(ws, "MODULE.bazel"), `module(name = "demo")`)
	writeFile(t, filepath.Join(ws, "a", "BUILD.bazel"), "")
	file := filepath.Join(sub, "defs.bzl")
	writeFile(t, file, "x = 1\n")

	loc := bazelworkspace.NewLocator()

	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, ok := loc.Locate(file, ws)
			if !ok {
				t.Errorf("Locate(%q, %q) failed", file, ws)
				return
			}
			if got.Root != ws || got.Package != "a" || got.Label != "b/c/defs.bzl" {
				t.Errorf("Locate() = %+v", got)
			}
		}()
	}
	wg.Wait()

	// File outside limit must not match.
	outside := filepath.Join(tmp, "other.bzl")
	writeFile(t, outside, "x = 1\n")
	if got, ok := loc.Locate(outside, ws); ok {
		t.Fatalf("Locate(outside, limit) = %+v, want false", got)
	}

	// Unbounded search without limit.
	got, ok := loc.Locate(file, "")
	if !ok || got.Root != ws || got.Package != "a" || got.Label != "b/c/defs.bzl" {
		t.Fatalf("Locate(unbounded) = %+v, %v", got, ok)
	}
}

func TestRelSlash(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	got, ok := bazelworkspace.RelSlash(root, filepath.Join(root, "a", "b.bzl"))
	if !ok || got != "a/b.bzl" {
		t.Fatalf("RelSlash = %q, %v; want a/b.bzl, true", got, ok)
	}
	if got, ok := bazelworkspace.RelSlash(root, root); !ok || got != "" {
		t.Fatalf("RelSlash(root, root) = %q, %v; want '', true", got, ok)
	}
	if _, ok := bazelworkspace.RelSlash(root, filepath.Dir(root)); ok {
		t.Fatal("RelSlash(parent) succeeded, want false")
	}
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
