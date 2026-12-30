package bazelworkspace_test

import (
	"testing"

	bazelworkspace "github.com/albertocavalcante/bazel-workspace-go"
)

func TestIsLabel(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{":defs.bzl", true},
		{"//pkg:defs.bzl", true},
		{"@repo//pkg:defs.bzl", true},
		{"@@repo//pkg:defs.bzl", true},
		{"defs.bzl", false},
		{"./defs.bzl", false},
	} {
		if got := bazelworkspace.IsLabel(tc.in); got != tc.want {
			t.Errorf("IsLabel(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseLabelValid(t *testing.T) {
	cases := []struct {
		in      string
		want    bazelworkspace.Label
		fromPkg string
		wantRel string
	}{
		{
			in:      ":defs.bzl",
			want:    bazelworkspace.Label{Relative: true, File: "defs.bzl"},
			fromPkg: "a/b",
			wantRel: "a/b/defs.bzl",
		},
		{
			in:      "//:defs.bzl",
			want:    bazelworkspace.Label{File: "defs.bzl"},
			fromPkg: "a/b",
			wantRel: "defs.bzl",
		},
		{
			in:      "//pkg/sub:defs.bzl",
			want:    bazelworkspace.Label{Package: "pkg/sub", File: "defs.bzl"},
			fromPkg: "",
			wantRel: "pkg/sub/defs.bzl",
		},
		{
			in:      "@//pkg:defs.bzl",
			want:    bazelworkspace.Label{Main: true, Package: "pkg", File: "defs.bzl"},
			fromPkg: "",
			wantRel: "pkg/defs.bzl",
		},
		{
			in:      "@@//pkg:defs.bzl",
			want:    bazelworkspace.Label{Main: true, Canonical: true, Package: "pkg", File: "defs.bzl"},
			fromPkg: "",
			wantRel: "pkg/defs.bzl",
		},
		{
			in:      "@rules_go//go:def.bzl",
			want:    bazelworkspace.Label{Repo: "rules_go", Package: "go", File: "def.bzl"},
			fromPkg: "",
			wantRel: "go/def.bzl",
		},
		{
			in:      "@@rules_go+//go:def.bzl",
			want:    bazelworkspace.Label{Repo: "rules_go+", Canonical: true, Package: "go", File: "def.bzl"},
			fromPkg: "",
			wantRel: "go/def.bzl",
		},
	}

	for _, tc := range cases {
		got, err := bazelworkspace.ParseLabel(tc.in)
		if err != nil {
			t.Errorf("ParseLabel(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseLabel(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
		if got.String() != tc.in {
			t.Errorf("Label.String() = %q, want %q", got.String(), tc.in)
		}
		if rel := got.RepoRelPath(tc.fromPkg); rel != tc.wantRel {
			t.Errorf("RepoRelPath(%q) = %q, want %q", tc.fromPkg, rel, tc.wantRel)
		}
	}
}

func TestParseLabelInvalid(t *testing.T) {
	invalid := []string{
		":",
		"//pkg:",
		"//pkg/defs.bzl",
		"@repo",
		"@repo/pkg:defs.bzl",
		"@repo:defs.bzl",
		"//pkg:a:b.bzl",
		"//a/../b:defs.bzl",
		"//a/./b:defs.bzl",
		"//a//b:defs.bzl",
		"//pkg:../defs.bzl",
		"//pkg:a\\b.bzl",
		"//pkg:a\x00b.bzl",
	}
	for _, in := range invalid {
		if got, err := bazelworkspace.ParseLabel(in); err == nil {
			t.Errorf("ParseLabel(%q) = %+v, want error", in, got)
		}
	}
}
