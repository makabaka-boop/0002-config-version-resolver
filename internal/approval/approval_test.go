package approval

import "testing"

func TestStatusTerminal(t *testing.T) {
	if StatusPending.IsTerminal() {
		t.Fatal("PENDING should not be terminal")
	}
	if !StatusApproved.IsTerminal() {
		t.Fatal("APPROVED should be terminal")
	}
	if !StatusRejected.IsTerminal() {
		t.Fatal("REJECTED should be terminal")
	}
}
