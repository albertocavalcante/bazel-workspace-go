// Package bazelworkspace provides Bazel repository/package boundary discovery,
// .bazelignore matching, canonical load-label parsing, static MODULE.bazel
// analysis, and Starlark load-graph cycle detection.
package bazelworkspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// RepoRootMarkers lists Bazel's repository boundary marker files.
// https://bazel.build/external/overview#repository
var RepoRootMarkers = []string{"MODULE.bazel", "REPO.bazel", "WORKSPACE.bazel", "WORKSPACE"}

// WorkspaceRootMarkers lists Bazel workspace root marker files (excluding REPO.bazel).
var WorkspaceRootMarkers = []string{"MODULE.bazel", "WORKSPACE.bazel", "WORKSPACE"}

// PackageFiles lists the files that mark a directory as a Bazel package.
// https://bazel.build/concepts/build-files
var PackageFiles = []string{"BUILD.bazel", "BUILD"}

// FS abstracts file existence and reads so callers (such as LSP servers with
// unsaved buffers) can overlay in-memory files on top of the OS filesystem.
type FS interface {
	FileExists(path string) bool
	ReadFile(path string) ([]byte, error)
}

// OSFS implements FS against the host operating system, treating only regular
// files (following no directory/device tricks) as existing markers.
type OSFS struct{}

// FileExists reports whether path exists as a regular file.
func (OSFS) FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// ReadFile reads path from disk.
func (OSFS) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path) //nolint:gosec // callers supply workspace file paths to read
}

func defaultFS(fs FS) FS {
	if fs != nil {
		return fs
	}
	return OSFS{}
}

// HasMarker reports whether dir contains any of the named marker files.
func HasMarker(fs FS, dir string, markers []string) bool {
	fs = defaultFS(fs)
	for _, name := range markers {
		if fs.FileExists(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

// FindRepoRoot returns the nearest ancestor directory at or above absFile that
// contains any marker in WorkspaceRootMarkers (MODULE.bazel, WORKSPACE.bazel,
// WORKSPACE), or "" if none is found or absFile is not absolute.
func FindRepoRoot(fs FS, absFile string) string {
	return FindRepoRootWithMarkers(fs, absFile, WorkspaceRootMarkers)
}

// FindRepoRootWithMarkers returns the nearest ancestor directory at or above
// absFile containing any of markers, or "" if none is found.
func FindRepoRootWithMarkers(fs FS, absFile string, markers []string) string {
	if !filepath.IsAbs(absFile) {
		return ""
	}
	fs = defaultFS(fs)
	for dir := filepath.Dir(absFile); ; dir = filepath.Dir(dir) {
		if HasMarker(fs, dir, markers) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
	}
}

// FindPackageDir returns the nearest directory at or above absFile, bounded by
// repoRoot, that holds BUILD.bazel or BUILD. If none is found, it returns
// filepath.Dir(absFile).
func FindPackageDir(fs FS, repoRoot, absFile string) string {
	fs = defaultFS(fs)
	dir := filepath.Dir(absFile)
	rel, err := filepath.Rel(repoRoot, dir)
	if err != nil || !isLocalOrDot(rel) {
		return dir
	}
	for current := rel; ; current = filepath.Dir(current) {
		d := filepath.Join(repoRoot, current)
		if HasMarker(fs, d, PackageFiles) {
			return d
		}
		if current == "." {
			break
		}
	}
	return dir
}

// Location identifies where a file lives inside a Bazel workspace.
type Location struct {
	// Root is the workspace root directory containing MODULE.bazel/WORKSPACE.
	Root string
	// PackageDir is the directory containing the enclosing BUILD/BUILD.bazel file
	// (or Root if no BUILD file exists between the file and Root).
	PackageDir string
	// Package is the slash-separated package path relative to Root ("" for root package).
	Package string
	// Label is the slash-separated file path relative to PackageDir.
	Label string
}

// Locator caches directory -> workspace/package lookups safely across goroutines.
// When a non-empty limit is passed to Locate, marker checks stay confined inside
// limit via os.OpenRoot so symlinked ancestors cannot escape the workspace.
type Locator struct {
	mu       sync.RWMutex
	places   map[string]place
	roots    map[string]string
	packages map[string]bool
	markers  []string
}

type place struct {
	root   string
	pkgDir string
}

// NewLocator creates a Locator using WorkspaceRootMarkers (MODULE.bazel,
// WORKSPACE.bazel, WORKSPACE).
func NewLocator() *Locator {
	return NewLocatorWithMarkers(WorkspaceRootMarkers)
}

// NewLocatorWithMarkers creates a Locator using custom root markers.
func NewLocatorWithMarkers(markers []string) *Locator {
	return &Locator{
		places:   make(map[string]place),
		roots:    make(map[string]string),
		packages: make(map[string]bool),
		markers:  slices.Clone(markers),
	}
}

// Locate finds the nearest workspace and enclosing package for file.
// If limit is non-empty, the search stops at limit and confines metadata checks
// through os.OpenRoot(limit).
func (l *Locator) Locate(file, limit string) (Location, bool) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return Location{}, false
	}
	if limit != "" {
		limit, err = filepath.Abs(limit)
		if err != nil || !withinRoot(limit, abs) {
			return Location{}, false
		}
	}
	dir := filepath.Dir(abs)
	cacheKey := dir + "\x00" + limit

	l.mu.RLock()
	in, ok := l.places[cacheKey]
	l.mu.RUnlock()
	if !ok {
		in = l.findPlace(dir, limit)
		l.mu.Lock()
		l.places[cacheKey] = in
		l.mu.Unlock()
	}
	if in.root == "" {
		return Location{}, false
	}
	pkg, err := filepath.Rel(in.root, in.pkgDir)
	if err != nil {
		return Location{}, false
	}
	if pkg == "." {
		pkg = ""
	}
	label, err := filepath.Rel(in.pkgDir, abs)
	if err != nil || !filepath.IsLocal(label) {
		return Location{}, false
	}
	return Location{
		Root:       in.root,
		PackageDir: in.pkgDir,
		Package:    filepath.ToSlash(pkg),
		Label:      filepath.ToSlash(label),
	}, true
}

func (l *Locator) findPlace(dir, limit string) place {
	var root string
	var boundary *os.Root
	var err error
	if limit != "" {
		boundary, err = os.OpenRoot(limit)
		if err != nil {
			return place{}
		}
		defer func() { _ = boundary.Close() }()
	}
	if boundary != nil {
		root = l.rootInBoundary(boundary, limit, dir)
	} else {
		root = l.rootAbove(dir)
	}
	if root == "" {
		return place{}
	}
	relDir, err := filepath.Rel(root, dir)
	if err != nil || !withinRoot(root, dir) {
		return place{}
	}
	return l.packageUnder(boundary, limit, root, relDir)
}

func (l *Locator) rootInBoundary(boundary *os.Root, limit, dir string) string {
	relative, err := filepath.Rel(limit, dir)
	if err != nil || !isLocalOrDot(relative) {
		return ""
	}
	for current := relative; ; current = filepath.Dir(current) {
		d := filepath.Join(limit, current)
		if markerInRoot(boundary, limit, d, l.markers...) {
			return d
		}
		if current == "." {
			return ""
		}
	}
}

func (l *Locator) packageUnder(boundary *os.Root, limit, root, relDir string) place {
	var packageRoot *os.Root
	defer func() {
		if packageRoot != nil {
			_ = packageRoot.Close()
		}
	}()
	for rel := relDir; ; rel = filepath.Dir(rel) {
		d := filepath.Join(root, rel)
		var isPackage, known bool
		if boundary == nil {
			l.mu.RLock()
			isPackage, known = l.packages[d]
			l.mu.RUnlock()
		}
		if !known {
			if packageRoot == nil {
				var err error
				if packageRoot, err = openWorkspace(boundary, limit, root); err != nil {
					return place{}
				}
			}
			isPackage = markerInRoot(packageRoot, root, d, PackageFiles...)
			if boundary == nil {
				l.mu.Lock()
				l.packages[d] = isPackage
				l.mu.Unlock()
			}
		}
		if isPackage {
			return place{root: root, pkgDir: d}
		}
		if rel == "." {
			return place{root: root, pkgDir: root}
		}
	}
}

func (l *Locator) rootAbove(dir string) string {
	l.mu.RLock()
	root, ok := l.roots[dir]
	l.mu.RUnlock()
	if ok {
		return root
	}
	if hasRegularMarker(dir, l.markers...) {
		root = dir
	} else if parent := filepath.Dir(dir); parent != dir {
		root = l.rootAbove(parent)
	}
	l.mu.Lock()
	l.roots[dir] = root
	l.mu.Unlock()
	return root
}

func openWorkspace(boundary *os.Root, limit, root string) (*os.Root, error) {
	if boundary == nil {
		return os.OpenRoot(root)
	}
	rel, err := filepath.Rel(limit, root)
	if err != nil {
		return nil, err
	}
	return boundary.OpenRoot(rel)
}

func hasRegularMarker(dir string, names ...string) bool {
	for _, name := range names {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func markerInRoot(root *os.Root, base, dir string, names ...string) bool {
	for _, name := range names {
		rel, err := filepath.Rel(base, filepath.Join(dir, name))
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		info, err := root.Lstat(rel)
		if err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func withinRoot(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && isLocalOrDot(rel)
}

func isLocalOrDot(rel string) bool {
	return rel == "." || filepath.IsLocal(rel)
}

// RelSlash returns the clean slash-separated path of absPath relative to root,
// or ("", false) if absPath is not at or below root.
func RelSlash(root, absPath string) (string, bool) {
	rel, err := filepath.Rel(root, absPath)
	if err != nil || !isLocalOrDot(rel) {
		return "", false
	}
	s := filepath.ToSlash(rel)
	if s == "." {
		return "", true
	}
	return strings.Trim(s, "/"), true
}
