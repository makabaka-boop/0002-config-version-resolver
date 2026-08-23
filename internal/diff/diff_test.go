package diff

import (
	"testing"

	"config-version-resolver/internal/model"
)

func TestDiffAddedRemovedChanged(t *testing.T) {
	before := []model.ResolutionResult{
		{PackageName: "a", LockedVersion: "1.0.0"},
		{PackageName: "b", LockedVersion: "2.0.0"},
	}
	after := []model.ResolutionResult{
		{PackageName: "a", LockedVersion: "1.1.0"},
		{PackageName: "c", LockedVersion: "3.0.0"},
	}
	changes := Diff(before, after)
	if len(changes) != 3 {
		t.Fatalf("expected 3 changes, got %d: %+v", len(changes), changes)
	}
	byName := map[string]Change{}
	for _, c := range changes {
		byName[c.PackageName] = c
	}
	if byName["a"].Kind != KindChanged || byName["a"].FromVersion != "1.0.0" || byName["a"].ToVersion != "1.1.0" {
		t.Fatalf("a change wrong: %+v", byName["a"])
	}
	if byName["b"].Kind != KindRemoved {
		t.Fatalf("b should be removed: %+v", byName["b"])
	}
	if byName["c"].Kind != KindAdded {
		t.Fatalf("c should be added: %+v", byName["c"])
	}
}

func TestDiffNoChange(t *testing.T) {
	before := []model.ResolutionResult{{PackageName: "a", LockedVersion: "1.0.0"}}
	after := []model.ResolutionResult{{PackageName: "a", LockedVersion: "1.0.0"}}
	changes := Diff(before, after)
	if len(changes) != 0 {
		t.Fatalf("expected no changes, got %+v", changes)
	}
	if changes == nil {
		t.Fatal("expected non-nil empty result")
	}
}

func TestDiffOrderedByName(t *testing.T) {
	before := []model.ResolutionResult{}
	after := []model.ResolutionResult{
		{PackageName: "z", LockedVersion: "1.0.0"},
		{PackageName: "a", LockedVersion: "1.0.0"},
	}
	changes := Diff(before, after)
	if changes[0].PackageName != "a" || changes[1].PackageName != "z" {
		t.Fatalf("expected alphabetical order, got %+v", changes)
	}
}
