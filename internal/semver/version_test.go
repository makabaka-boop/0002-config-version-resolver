package semver

import "testing"

func TestParse(t *testing.T) {
	v, err := Parse("1.2.3")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if v.Major != 1 || v.Minor != 2 || v.Patch != 3 {
		t.Fatalf("got %+v", v)
	}
}

func TestParsePrereleaseAndBuild(t *testing.T) {
	v, err := Parse("1.2.3-alpha.1+build.5")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if v.Prerelease != "alpha.1" || v.Build != "build.5" {
		t.Fatalf("got %+v", v)
	}
}

func TestParseInvalid(t *testing.T) {
	for _, s := range []string{"1.2", "1.2.3.4", "a.b.c", "01.2.3", "", "1.2.3-", "1.2.3+"} {
		if IsValid(s) {
			t.Errorf("expected %q invalid", s)
		}
	}
}

func TestCompareRelease(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.1", -1},
		{"1.0.1", "1.0.0", 1},
		{"1.2.0", "1.3.0", -1},
		{"2.0.0", "1.9.9", 1},
		{"1.0.0", "1.0.0", 0},
	}
	for _, c := range cases {
		a, _ := Parse(c.a)
		b, _ := Parse(c.b)
		if got := a.Compare(b); got != c.want {
			t.Errorf("Compare(%s,%s)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestComparePrereleaseLower(t *testing.T) {
	rel, _ := Parse("1.0.0")
	pre, _ := Parse("1.0.0-rc.1")
	if rel.Compare(pre) <= 0 {
		t.Errorf("release should be higher than prerelease")
	}
	if a, _ := Parse("1.0.0-alpha"); a.Compare(pre) >= 0 {
		t.Errorf("alpha < rc.1 expected")
	}
}

func TestCompareBuildIgnored(t *testing.T) {
	a, _ := Parse("1.0.0+a")
	b, _ := Parse("1.0.0+b")
	if a.Compare(b) != 0 {
		t.Errorf("build metadata must be ignored")
	}
}

func TestCompareNumericIdentifier(t *testing.T) {
	a, _ := Parse("1.0.0-1")
	b, _ := Parse("1.0.0-2")
	if a.Compare(b) >= 0 {
		t.Errorf("1 < 2 expected for numeric prerelease")
	}
}
