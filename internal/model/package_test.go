package model

import "testing"

func TestValidPackageName(t *testing.T) {
	valid := []string{"app", "my-app", "my_app", "foo.bar", "a-b.c_d", "x1"}
	for _, s := range valid {
		if !ValidPackageName(s) {
			t.Errorf("expected %q valid", s)
		}
	}
	invalid := []string{"", "App", "foo..bar", ".foo", "foo.", "-foo", "foo-", "_foo", "foo bar"}
	for _, s := range invalid {
		if ValidPackageName(s) {
			t.Errorf("expected %q invalid", s)
		}
	}
}
