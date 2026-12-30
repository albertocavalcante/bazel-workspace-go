package bazelworkspace_test

import (
	"path/filepath"
	"testing"

	bazelworkspace "github.com/albertocavalcante/bazel-workspace-go"
)

func TestLoadModuleAndIncludes(t *testing.T) {
	root := t.TempDir()
	fs := memFS{
		filepath.Join(root, "MODULE.bazel"): append([]byte{0xEF, 0xBB, 0xBF}, []byte(`
module(name = "my_mod", repo_name = "my_alias")

bazel_dep(name = "rules_go", version = "0.59.0", repo_name = "io_bazel_rules_go")
bazel_dep(name = "buildifier_prebuilt", version = "8.0.0", dev_dependency = True)

dev_ext = use_extension("//dev:ext.bzl", "ext", dev_dependency = True)
use_repo(dev_ext, "dev_tool", aliased_dev = "orig_dev")

prod_ext = use_extension("//prod:ext.bzl", "ext")
use_repo(prod_ext, "prod_tool")

http_archive = use_repo_rule("//tools:repo.bzl", "http_archive")
http_archive(name = "custom_repo")
http_archive(name = "custom_dev_repo", dev_dependency = True)

include("//deps:extra.MODULE.bazel")
`)...),
		filepath.Join(root, "deps", "extra.MODULE.bazel"): []byte(`
bazel_dep(name = "protobuf", version = "33.4")
include("//:MODULE.bazel") # cycle must not loop forever
`),
	}

	mod, err := bazelworkspace.LoadModule(fs, root)
	if err != nil {
		t.Fatalf("LoadModule() error: %v", err)
	}
	if mod == nil || !mod.Present {
		t.Fatal("LoadModule() returned nil or not present")
	}
	if mod.SelfName() != "my_alias" {
		t.Errorf("SelfName() = %q, want my_alias", mod.SelfName())
	}
	if !mod.IsSelfRepo("my_alias") || !mod.IsSelfRepo("my_mod") || mod.IsSelfRepo("other") {
		t.Errorf("IsSelfRepo checks failed")
	}
	if alias, ok := mod.RenamedTarget("rules_go"); !ok || alias != "io_bazel_rules_go" {
		t.Errorf("RenamedTarget(rules_go) = %q, %v", alias, ok)
	}
	if !mod.IsDevOnlyRepo("buildifier_prebuilt") || !mod.IsDevOnlyRepo("dev_tool") || !mod.IsDevOnlyRepo("aliased_dev") || !mod.IsDevOnlyRepo("custom_dev_repo") {
		t.Errorf("expected dev-only repos to report true")
	}
	if mod.IsDevOnlyRepo("io_bazel_rules_go") || mod.IsDevOnlyRepo("prod_tool") || mod.IsDevOnlyRepo("custom_repo") || mod.IsDevOnlyRepo("protobuf") {
		t.Errorf("expected non-dev repos to report false")
	}
	if !mod.IsDevOnlyExtension("dev/ext.bzl") || mod.IsDevOnlyExtension("prod/ext.bzl") || mod.IsDevOnlyExtension("tools/repo.bzl") {
		t.Errorf("unexpected IsDevOnlyExtension results: %+v", mod.ExtensionFiles)
	}
}

func TestBazelModuleName(t *testing.T) {
	dir := t.TempDir()
	if got := bazelworkspace.BazelModuleName(dir); got != "" {
		t.Fatalf("BazelModuleName(missing) = %q, want empty", got)
	}
	writeFile(t, filepath.Join(dir, "MODULE.bazel"), `module(name = "alpha", version = "1.0.0")`)
	if got := bazelworkspace.BazelModuleName(dir); got != "alpha" {
		t.Fatalf("BazelModuleName = %q, want alpha", got)
	}
	writeFile(t, filepath.Join(dir, "MODULE.bazel"), `module(name = "alpha", repo_name = "beta")`)
	if got := bazelworkspace.BazelModuleName(dir); got != "beta" {
		t.Fatalf("BazelModuleName(repo_name) = %q, want beta", got)
	}
	// Dynamic kwargs must return "".
	writeFile(t, filepath.Join(dir, "MODULE.bazel"), `module(name = "alpha", **extra)`)
	if got := bazelworkspace.BazelModuleName(dir); got != "" {
		t.Fatalf("BazelModuleName(kwargs) = %q, want empty", got)
	}
}
