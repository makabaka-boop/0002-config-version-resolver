package parser

import (
	"testing"

	"config-version-resolver/internal/semver"
)

func mustV(t *testing.T, s string) semver.Version {
	t.Helper()
	v, err := semver.Parse(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func TestParseConstraintRange(t *testing.T) {
	c, err := ParseConstraint(">=1.2.0,<2.0.0")
	if err != nil {
		t.Fatalf("ParseConstraint: %v", err)
	}
	if len(c.Intervals) != 2 {
		t.Fatalf("got %d intervals", len(c.Intervals))
	}
	if !c.Contains(mustV(t, "1.5.0")) {
		t.Errorf("1.5.0 should satisfy >=1.2.0,<2.0.0")
	}
	if c.Contains(mustV(t, "2.0.0")) {
		t.Errorf("2.0.0 should not satisfy >=1.2.0,<2.0.0")
	}
	if c.Contains(mustV(t, "1.1.9")) {
		t.Errorf("1.1.9 should not satisfy >=1.2.0")
	}
}

func TestParseConstraintExact(t *testing.T) {
	c, err := ParseConstraint("=1.0.0")
	if err != nil {
		t.Fatalf("ParseConstraint: %v", err)
	}
	if !c.Contains(mustV(t, "1.0.0")) {
		t.Errorf("1.0.0 should satisfy =1.0.0")
	}
	if c.Contains(mustV(t, "1.0.1")) {
		t.Errorf("1.0.1 should not satisfy =1.0.0")
	}
}

func TestParseConstraintErrors(t *testing.T) {
	for _, s := range []string{"", " ", "~1.0.0", ">=1.0.0,", ",>=1.0.0", "1.0.0", ">=abc"} {
		if _, err := ParseConstraint(s); err == nil {
			t.Errorf("expected error for %q", s)
		}
	}
}

func TestContainsConjunction(t *testing.T) {
	c, _ := ParseConstraint(">1.0.0,<2.0.0")
	if !c.Contains(mustV(t, "1.0.1")) {
		t.Errorf("1.0.1 satisfies >1.0.0,<2.0.0")
	}
	if c.Contains(mustV(t, "1.0.0")) {
		t.Errorf("1.0.0 excluded by strict >")
	}
}
