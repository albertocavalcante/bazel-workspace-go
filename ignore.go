package bazelworkspace

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Ignore holds the directories that a .bazelignore file excludes.
type Ignore struct {
	prefixes []string
}

// lineEnds turns every line ending that Bazel accepts into "\n".
var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// ParseIgnore parses the contents of a .bazelignore file as Bazel does.
//
// A line is a directory relative to the repository root, without wildcards.
// Bazel skips only empty lines and lines that start with "#", and trims
// nothing: " gen" and "gen " name directories with a space. The entry "."
// excludes the whole repository. An entry that leads out of the repository,
// such as "../gen", excludes nothing.
//
// An absolute path or a NUL character is an error, as in Bazel.
func ParseIgnore(data []byte) (*Ignore, error) {
	var prefixes []string
	number := 0
	for line := range strings.SplitSeq(lineEnds.Replace(string(data)), "\n") {
		number++
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.ContainsRune(line, 0) {
			return nil, fmt.Errorf("line %d: %q has a NUL character", number, line)
		}
		// A backslash separates directories only on Windows.
		slashed := filepath.ToSlash(line)
		if strings.HasPrefix(slashed, "/") || filepath.VolumeName(line) != "" {
			return nil, fmt.Errorf("line %d: %q cannot be an absolute path", number, line)
		}
		prefix := path.Clean(slashed)
		if prefix == ".." || strings.HasPrefix(prefix, "../") {
			continue
		}
		prefixes = append(prefixes, prefix)
	}
	return &Ignore{prefixes: prefixes}, nil
}

// LoadIgnore reads and parses <repoRoot>/.bazelignore. Without such a file,
// nothing is ignored. A file that exists for fs but cannot be read or parsed is
// an error.
func LoadIgnore(fs FS, repoRoot string) (*Ignore, error) {
	fs = defaultFS(fs)
	ignorePath := filepath.Join(repoRoot, ".bazelignore")
	if !fs.FileExists(ignorePath) {
		return &Ignore{}, nil
	}
	data, err := fs.ReadFile(ignorePath)
	if err != nil {
		return nil, fmt.Errorf("read .bazelignore: %w", err)
	}
	ignore, err := ParseIgnore(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ignorePath, err)
	}
	return ignore, nil
}

// Prefixes returns a copy of the ignored directories, normalized. "." is the
// whole repository.
func (ig *Ignore) Prefixes() []string {
	if ig == nil || len(ig.prefixes) == 0 {
		return nil
	}
	return slices.Clone(ig.prefixes)
}

// Match reports whether a repo-relative slash-separated path is an ignored
// directory or lies in one. The path "" or "." is the repository root.
func (ig *Ignore) Match(relSlash string) bool {
	if ig == nil {
		return false
	}
	relSlash = strings.Trim(relSlash, "/")
	for _, prefix := range ig.prefixes {
		if prefix == "." || relSlash == prefix || strings.HasPrefix(relSlash, prefix+"/") {
			return true
		}
	}
	return false
}
