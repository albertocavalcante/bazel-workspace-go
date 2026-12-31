package bazelworkspace_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	bazelworkspace "github.com/albertocavalcante/bazel-workspace-go"
)

// The expectations were checked against `bazel query //...` of Bazel 9.4.0.
func TestParseIgnore(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []string
	}{
		{"empty", "", nil},
		{"blank lines and comments", "\n# gen\n#gen\n\n", nil},
		{"directories", "gen\nthird_party/gen\n", []string{"gen", "third_party/gen"}},
		{"no newline at the end", "gen", []string{"gen"}},
		{"normalized", "./gen\na//b/\na/../c\n", []string{"gen", "a/b", "c"}},
		{"CRLF", "gen\r\nkeep\r\n", []string{"gen", "keep"}},
		{"CR", "gen\rkeep", []string{"gen", "keep"}},
		{"spaces are part of the name", " gen\ngen \n  \n", []string{" gen", "gen ", "  "}},
		{"a comment starts the line", " #gen\ngen #gen\n", []string{" #gen", "gen #gen"}},
		{"no wildcards", "gen/*\n!gen\n", []string{"gen/*", "!gen"}},
		{"outside the repository", "..\n../gen\na/../../gen\n", nil},
		{"a name that starts with dots", "..gen\n", []string{"..gen"}},
		{"the repository itself", ".\n", []string{"."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ig, err := bazelworkspace.ParseIgnore([]byte(tc.text))
			if err != nil {
				t.Fatal(err)
			}
			if got := ig.Prefixes(); !slices.Equal(got, tc.want) {
				t.Errorf("Prefixes() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseIgnoreErrors(t *testing.T) {
	for text, want := range map[string]string{
		"gen\n/\n":         `line 2: "/" cannot be an absolute path`,
		"gen\r\n/keep\r\n": `line 2: "/keep" cannot be an absolute path`,
		"gen\n\na\x00z\n":  `line 3: "a\x00z" has a NUL character`,
	} {
		_, err := bazelworkspace.ParseIgnore([]byte(text))
		if err == nil || err.Error() != want {
			t.Errorf("ParseIgnore(%q): error = %v, want %s", text, err, want)
		}
	}
}

func TestIgnoreMatch(t *testing.T) {
	for _, tc := range []struct {
		text, path string
		want       bool
	}{
		{"third_party/gen\n", "third_party/gen", true},
		{"third_party/gen\n", "third_party/gen/a.bzl", true},
		{"third_party/gen\n", "third_party/generated/a.bzl", false},
		{"third_party/gen\n", "third_party", false},
		{"e2e\n", "/e2e/sub/BUILD.bazel", true},
		{"e2e\n", "sub/e2e/BUILD.bazel", false},
		{"e2e\n", "", false},
		{"e2e\n", ".", false},
		{"e2e \n", "e2e/BUILD.bazel", false},
		{".\n", "a/BUILD.bazel", true},
		{".\n", "", true},
	} {
		ig, err := bazelworkspace.ParseIgnore([]byte(tc.text))
		if err != nil {
			t.Fatal(err)
		}
		if got := ig.Match(tc.path); got != tc.want {
			t.Errorf("%q: Match(%q) = %v, want %v", tc.text, tc.path, got, tc.want)
		}
	}
	if (*bazelworkspace.Ignore)(nil).Match("a") {
		t.Error("a nil Ignore matched a path")
	}
}

func TestLoadIgnore(t *testing.T) {
	root := t.TempDir()
	if ig, err := bazelworkspace.LoadIgnore(nil, root); err != nil || ig.Match("foo/a.bzl") {
		t.Fatalf("no .bazelignore: %v, error %v", ig.Prefixes(), err)
	}
	file := filepath.Join(root, ".bazelignore")
	writeFile(t, file, "ignored_dir\n")
	ig, err := bazelworkspace.LoadIgnore(nil, root)
	if err != nil || !ig.Match("ignored_dir/defs.bzl") || ig.Match("other/defs.bzl") {
		t.Fatalf("LoadIgnore = %v, error %v", ig.Prefixes(), err)
	}
	writeFile(t, file, "/ignored_dir\n")
	if _, err := bazelworkspace.LoadIgnore(nil, root); err == nil || !strings.Contains(err.Error(), file) {
		t.Errorf("absolute path: error = %v, want one that names %s", err, file)
	}
	if _, err := bazelworkspace.LoadIgnore(unreadableFS{}, root); !errors.Is(err, errUnreadable) {
		t.Errorf("unreadable file: error = %v", err)
	}
}

var errUnreadable = errors.New("unreadable")

// unreadableFS has every file and can read none.
type unreadableFS struct{}

func (unreadableFS) FileExists(string) bool          { return true }
func (unreadableFS) ReadFile(string) ([]byte, error) { return nil, errUnreadable }
