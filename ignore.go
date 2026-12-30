package bazelworkspace

import (
	"path/filepath"
	"slices"
	"strings"
)

// Ignore holds normalized directory prefixes loaded from a .bazelignore file.
type Ignore struct {
	prefixes []string
}

// ParseIgnore parses the contents of a .bazelignore file.
// Blank lines, comments (#...), and path-escaping entries (..) are skipped.
func ParseIgnore(data []byte) *Ignore {
	var prefixes []string
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		p := filepath.ToSlash(filepath.Clean(strings.Trim(trimmed, "/")))
		if p == "" || p == "." || strings.HasPrefix(p, "..") {
			continue
		}
		prefixes = append(prefixes, p)
	}
	return &Ignore{prefixes: prefixes}
}

// LoadIgnore reads and parses <repoRoot>/.bazelignore if present.
// Returns an empty Ignore when the file is missing or unreadable.
func LoadIgnore(fs FS, repoRoot string) *Ignore {
	fs = defaultFS(fs)
	ignorePath := filepath.Join(repoRoot, ".bazelignore")
	if !fs.FileExists(ignorePath) {
		return &Ignore{}
	}
	data, err := fs.ReadFile(ignorePath)
	if err != nil {
		return &Ignore{}
	}
	return ParseIgnore(data)
}

// Prefixes returns a copy of the normalized ignored directory prefixes.
func (ig *Ignore) Prefixes() []string {
	if ig == nil || len(ig.prefixes) == 0 {
		return nil
	}
	return slices.Clone(ig.prefixes)
}

// Match reports whether a repo-relative slash-separated path falls inside any
// .bazelignore directory prefix.
func (ig *Ignore) Match(relSlash string) bool {
	if ig == nil || len(ig.prefixes) == 0 || relSlash == "" || relSlash == "." {
		return false
	}
	relSlash = strings.Trim(relSlash, "/")
	for _, prefix := range ig.prefixes {
		if relSlash == prefix || strings.HasPrefix(relSlash, prefix+"/") {
			return true
		}
	}
	return false
}
