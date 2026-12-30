package bazelworkspace_test

import (
	"slices"
	"testing"

	bazelworkspace "github.com/albertocavalcante/bazel-workspace-go"
)

func TestLoadGraphTraversalAndCycles(t *testing.T) {
	g := bazelworkspace.NewLoadGraph()
	g.AddEdge("a.bzl", "b.bzl")
	g.AddEdge("a.bzl", "b.bzl") // duplicate ignored
	g.AddEdge("b.bzl", "c.bzl")
	g.AddEdge("d.bzl", "b.bzl")

	if got := g.Imports("a.bzl"); !slices.Equal(got, []string{"b.bzl"}) {
		t.Fatalf("Imports(a.bzl) = %v", got)
	}
	if got := g.Importers("b.bzl"); !slices.Equal(got, []string{"a.bzl", "d.bzl"}) {
		t.Fatalf("Importers(b.bzl) = %v", got)
	}
	if got := g.AllImports("a.bzl"); !slices.Equal(got, []string{"b.bzl", "c.bzl"}) {
		t.Fatalf("AllImports(a.bzl) = %v", got)
	}
	if got := g.AllImporters("c.bzl"); !slices.Equal(got, []string{"a.bzl", "b.bzl", "d.bzl"}) {
		t.Fatalf("AllImporters(c.bzl) = %v", got)
	}
	if cycles := g.DetectCycles(); len(cycles) != 0 {
		t.Fatalf("DetectCycles(acyclic) = %v, want empty", cycles)
	}

	g.AddEdge("c.bzl", "a.bzl")
	cycles := g.DetectCycles()
	if len(cycles) != 1 || !slices.Equal(cycles[0], []string{"a.bzl", "b.bzl", "c.bzl", "a.bzl"}) {
		t.Fatalf("DetectCycles() = %v", cycles)
	}
}
