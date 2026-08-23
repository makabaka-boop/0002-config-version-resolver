package graph

import (
	"testing"

	"config-version-resolver/internal/model"
)

func TestBuildDeterministic(t *testing.T) {
	pkgs := []model.Package{
		{Name: "app", Version: "1.0.0", Dependencies: []model.Dependency{{Name: "lib", Constraint: ">=1.0.0"}}},
		{Name: "lib", Version: "1.5.0"},
	}
	results := []model.ResolutionResult{
		{PackageName: "app", LockedVersion: "1.0.0"},
		{PackageName: "lib", LockedVersion: "1.5.0"},
	}
	g := Build(pkgs, results)
	if len(g.Nodes) != 2 {
		t.Fatalf("nodes=%d", len(g.Nodes))
	}
	if len(g.Edges) != 1 {
		t.Fatalf("edges=%d", len(g.Edges))
	}
	if g.Edges[0].From != "app" || g.Edges[0].To != "lib" {
		t.Fatalf("unexpected edge: %+v", g.Edges[0])
	}
	if g.Nodes[0].Name != "app" || g.Nodes[1].Name != "lib" {
		t.Fatalf("unexpected node order: %+v", g.Nodes)
	}
}

func TestBuildDeduplicatesEdges(t *testing.T) {
	pkgs := []model.Package{
		{Name: "app", Dependencies: []model.Dependency{{Name: "x"}, {Name: "x"}}},
	}
	results := []model.ResolutionResult{{PackageName: "app", LockedVersion: "1.0.0"}}
	g := Build(pkgs, results)
	if len(g.Edges) != 1 {
		t.Fatalf("expected deduplicated edges, got %d", len(g.Edges))
	}
}

func TestBuildNoEdgesSerializeEmpty(t *testing.T) {
	pkgs := []model.Package{{Name: "a", Version: "1.0.0"}}
	results := []model.ResolutionResult{{PackageName: "a", LockedVersion: "1.0.0"}}
	g := Build(pkgs, results)
	if g.Edges == nil {
		t.Fatal("expected non-nil empty edges slice")
	}
}
