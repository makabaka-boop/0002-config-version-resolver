package resolver

import (
	"reflect"
	"testing"

	"config-version-resolver/internal/model"
)

func pkgs(name, version string, deps ...model.Dependency) model.Package {
	return model.Package{Name: name, Version: version, Dependencies: deps}
}

func dep(name, constraint string) model.Dependency {
	return model.Dependency{Name: name, Constraint: constraint}
}

func TestResolveHappyPathDeterministic(t *testing.T) {
	in := []model.Package{
		pkgs("zeta", "1.0.0"),
		pkgs("alpha", "2.0.0", dep("zeta", ">=1.0.0")),
		pkgs("mid", "1.5.0", dep("alpha", ">=2.0.0")),
	}
	res := New().Resolve(in)
	if res.Status != model.StatusResolved {
		t.Fatalf("status=%s", res.Status)
	}
	if len(res.Resolved) != 3 {
		t.Fatalf("got %d results", len(res.Resolved))
	}
	want := []string{"alpha", "mid", "zeta"}
	for i, w := range want {
		if res.Resolved[i].PackageName != w {
			t.Fatalf("result[%d]=%s want %s", i, res.Resolved[i].PackageName, w)
		}
	}
}

func TestResolveDoesNotMutateInputSlices(t *testing.T) {
	in := []model.Package{
		pkgs("lib", "1.5.0"),
		pkgs("app", "1.0.0",
			dep("zeta", ">=1.0.0"),
			dep("lib", ">=1.0.0"),
		),
		pkgs("zeta", "1.0.0"),
	}
	want := append([]model.Package(nil), in...)
	want[1].Dependencies = append([]model.Dependency(nil), in[1].Dependencies...)

	result := New().Resolve(in)
	if result.Status != model.StatusResolved {
		t.Fatalf("status=%s want RESOLVED", result.Status)
	}
	if !reflect.DeepEqual(in, want) {
		t.Fatalf("Resolve mutated input slices: got %#v want %#v", in, want)
	}
}

func TestResolveConflictDisjointRanges(t *testing.T) {
	in := []model.Package{
		pkgs("a", "1.0.0", dep("c", ">=1.0.0,<2.0.0")),
		pkgs("b", "1.0.0", dep("c", ">=3.0.0")),
		pkgs("c", "1.5.0"),
	}
	res := New().Resolve(in)
	if res.Status != model.StatusConflicted {
		t.Fatalf("status=%s want CONFLICTED", res.Status)
	}
	if len(res.Conflicts) == 0 {
		t.Fatal("expected conflicts")
	}
}

func TestResolveVersionSatisfactionConflict(t *testing.T) {
	// c is declared 1.5.0 but b requires >=3.0.0, which 1.5.0 does not satisfy.
	in := []model.Package{
		pkgs("b", "1.0.0", dep("c", ">=3.0.0")),
		pkgs("c", "1.5.0"),
	}
	res := New().Resolve(in)
	if res.Status != model.StatusConflicted {
		t.Fatalf("status=%s want CONFLICTED", res.Status)
	}
	if len(res.Conflicts) == 0 {
		t.Fatal("expected version satisfaction conflict")
	}
}

func TestResolveOverlappingRangesNoConflict(t *testing.T) {
	in := []model.Package{
		pkgs("a", "1.0.0", dep("c", ">=1.0.0,<3.0.0")),
		pkgs("b", "1.0.0", dep("c", ">=2.0.0,<4.0.0")),
		pkgs("c", "2.5.0"),
	}
	res := New().Resolve(in)
	if res.Status != model.StatusResolved {
		t.Fatalf("status=%s want RESOLVED", res.Status)
	}
}
