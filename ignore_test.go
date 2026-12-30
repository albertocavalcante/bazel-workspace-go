package bazelworkspace_test

import (
	"path/filepath"
	"slices"
	"testing"

	bazelworkspace "github.com/albertocavalcante/bazel-workspace-go"
)

func TestParseAndMatchIgnore(t *testing.T) {
	raw := []byte("# comment\n\n  third_party/gen/ \r\n./e2e\n../escape\n.\n/\nvendor\n")
	ig := bazelworkspace.ParseIgnore(raw)
	want := []string{"third_party/gen", "e2e", "vendor"}
	if got := ig.Prefixes(); !slices.Equal(got, want) {
		t.Fatalf("Prefixes() = %v, want %v", got, want)
	}

	cases := []struct {
		path string
		want bool
	}{
		{"third_party/gen", true},
		{"third_party/gen/a.bzl", true},
		{"third_party/generated/a.bzl", false},
		{"/e2e/sub/BUILD.bazel", true},
		{"vendor/foo.bzl", true},
		{"src/foo.bzl", false},
		{"", false},
		{".", false},
	}
	for _, tc := range cases {
		if got := ig.Match(tc.path); got != tc.want {
			t.Errorf("Match(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestLoadIgnoreMissingAndPresent(t *testing.T) {
	root := t.TempDir()
	if ig := bazelworkspace.LoadIgnore(nil, root); ig.Match("foo/a.bzl") {
		t.Fatal("missing .bazelignore matched path")
	}
	writeFile(t, filepath.Join(root, ".bazelignore"), "ignored_dir\n")
	ig := bazelworkspace.LoadIgnore(nil, root)
	if !ig.Match("ignored_dir/defs.bzl") || ig.Match("other/defs.bzl") {
		t.Fatalf("unexpected LoadIgnore behavior: %v", ig.Prefixes())
	}
}
