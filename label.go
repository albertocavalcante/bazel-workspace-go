package bazelworkspace

import (
	"fmt"
	"path"
	"strings"
)

// Label is a parsed Bazel load label naming a Starlark file.
type Label struct {
	// Relative is set for ":file": relative to the importing file's package.
	Relative bool

	// Main is set for "@//pkg:file" and "@@//pkg:file": explicitly the main repo.
	Main bool

	// Repo is the repository name in "@repo//pkg:file" and "@@repo//pkg:file".
	// Empty for labels in the importing repository.
	Repo string

	// Canonical is set when Repo was written with "@@".
	Canonical bool

	// Package is the slash-separated package path, empty for the root package.
	Package string

	// File is the slash-separated file path inside the package.
	File string
}

// IsLabel reports whether module is written as a Bazel label (starting with
// ":", "//", or "@") rather than a plain relative path.
func IsLabel(module string) bool {
	return strings.HasPrefix(module, ":") || strings.HasPrefix(module, "//") || strings.HasPrefix(module, "@")
}

// ParseLabel parses a load label naming a file explicitly (such as ":defs.bzl",
// "//pkg:defs.bzl", "@repo//pkg:defs.bzl", or "@@repo//pkg:defs.bzl").
// No part of the parsed Package or File can contain backslashes, NUL bytes,
// empty segments, ".", or "..".
func ParseLabel(module string) (Label, error) {
	var label Label
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("invalid label %q: %s", module, fmt.Sprintf(format, args...))
	}

	rest := module
	if after, ok := strings.CutPrefix(rest, "@"); ok {
		rest, label.Canonical = strings.CutPrefix(after, "@")
		repo, below, ok := strings.Cut(rest, "//")
		if !ok {
			if i := strings.IndexAny(rest, "/:"); i >= 0 && !strings.HasSuffix(rest, "/") && !strings.HasSuffix(rest, ":") {
				at, tail := strings.TrimSuffix(module, rest), strings.TrimPrefix(rest[i:], "/")
				if !strings.Contains(tail, ":") {
					dir, base := path.Split(tail)
					tail = strings.TrimSuffix(dir, "/") + ":" + base
				}
				return Label{}, invalid("write %q", at+rest[:i]+"//"+tail)
			}
			return Label{}, invalid("it names no file; write %q", strings.TrimRight(module, "/:")+"//pkg:file.bzl")
		}
		label.Repo, label.Main = repo, repo == ""
		rest = "//" + below
	}
	if below, ok := strings.CutPrefix(rest, "//"); ok {
		pkg, file, ok := strings.Cut(below, ":")
		if !ok {
			dir, base := path.Split(below)
			if base == "" {
				return Label{}, invalid("it names no file")
			}
			prefix := strings.TrimSuffix(module, below)
			return Label{}, invalid("write %q", prefix+strings.TrimSuffix(dir, "/")+":"+base)
		}
		label.Package, label.File = pkg, file
	} else {
		label.Relative = true
		label.File = strings.TrimPrefix(rest, ":")
	}

	if label.File == "" {
		return Label{}, invalid("it names no file")
	}
	if strings.ContainsAny(rest, "\\\x00") {
		return Label{}, invalid(`"/" is the only separator`)
	}
	if strings.Contains(label.File, ":") {
		return Label{}, invalid(`it has more than one ":"`)
	}
	for _, part := range []string{label.Package, label.File} {
		if part == "" {
			continue
		}
		for elem := range strings.SplitSeq(part, "/") {
			if elem == "" || elem == "." || elem == ".." {
				return Label{}, invalid(`empty, "." and ".." path elements are not allowed`)
			}
		}
	}
	return label, nil
}

// String formats l back into canonical Bazel label syntax.
func (l Label) String() string {
	if l.Relative {
		return ":" + l.File
	}
	var b strings.Builder
	if l.Canonical {
		b.WriteString("@@")
		b.WriteString(l.Repo)
	} else if l.Main || l.Repo != "" {
		b.WriteByte('@')
		b.WriteString(l.Repo)
	}
	b.WriteString("//")
	b.WriteString(l.Package)
	b.WriteByte(':')
	b.WriteString(l.File)
	return b.String()
}

// RepoRelPath returns the repository-relative slash path for a local label.
// For Relative labels (":defs.bzl"), fromPkg supplies the importing file's
// slash-separated package path ("" for the root package).
func (l Label) RepoRelPath(fromPkg string) string {
	pkg := l.Package
	if l.Relative {
		pkg = fromPkg
	}
	return path.Join(pkg, l.File)
}
