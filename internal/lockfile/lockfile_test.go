package lockfile

import (
	"strings"
	"testing"

	"config-version-resolver/internal/model"
)

func TestWriteDeterministic(t *testing.T) {
	results := []model.ResolutionResult{
		{PackageName: "lib", LockedVersion: "1.5.0"},
		{PackageName: "app", LockedVersion: "1.0.0"},
	}
	a, err := Write(results, "req-1", "t")
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	b, err := Write([]model.ResolutionResult{
		{PackageName: "app", LockedVersion: "1.0.0"},
		{PackageName: "lib", LockedVersion: "1.5.0"},
	}, "req-1", "t")
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if string(a) != string(b) {
		t.Fatalf("Write not deterministic:\n%s\n%s", a, b)
	}
	if !strings.Contains(string(a), `"name": "app"`) {
		t.Fatalf("expected app before lib in output: %s", a)
	}
	if strings.Index(string(a), `"app"`) > strings.Index(string(a), `"lib"`) {
		t.Fatalf("app should sort before lib: %s", a)
	}
}

func TestParseRoundTripAndMatches(t *testing.T) {
	results := []model.ResolutionResult{
		{PackageName: "app", LockedVersion: "1.0.0"},
		{PackageName: "lib", LockedVersion: "1.5.0"},
	}
	data, err := Write(results, "req-1", "t")
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	lf, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !lf.Matches(results) {
		t.Fatalf("expected round-trip match")
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	cases := []string{
		`{"format":2,"packages":[{"name":"a","version":"1.0.0"}]}`,
		`{"format":1,"packages":[]}`,
		`{"format":1,"packages":[{"name":"A","version":"1.0.0"}]}`,
		`{"format":1,"packages":[{"name":"a","version":"bad"}]}`,
		`{"format":1,"packages":[{"name":"a","version":"1.0.0"},{"name":"a","version":"1.0.1"}]}`,
		`not json`,
	}
	for _, c := range cases {
		if _, err := Parse([]byte(c)); err == nil {
			t.Fatalf("expected error for %q", c)
		}
	}
}

func TestMatchesDifferentVersions(t *testing.T) {
	lf := &Lockfile{Format: FormatVersion, Packages: []Entry{{Name: "a", Version: "2.0.0"}}}
	if lf.Matches([]model.ResolutionResult{{PackageName: "a", LockedVersion: "1.0.0"}}) {
		t.Fatal("expected mismatch on different version")
	}
	if lf.Matches([]model.ResolutionResult{
		{PackageName: "a", LockedVersion: "2.0.0"},
		{PackageName: "b", LockedVersion: "1.0.0"},
	}) {
		t.Fatal("expected mismatch on different count")
	}
}
