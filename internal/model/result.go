package model

// ResolutionResult is a single locked (name, version) pair for a resolved request.
type ResolutionResult struct {
	ID            string `json:"id"`
	RequestID     string `json:"request_id"`
	PackageName   string `json:"package_name"`
	LockedVersion string `json:"locked_version"`
	ResolvedAt    string `json:"resolved_at"`
}

// ComparableResult is the portion of a resolution used when comparing a lock
// file with persisted results.
type ComparableResult struct {
	PackageName   string
	LockedVersion string
}

// SameComparableResults reports whether two ordered comparison result sets
// contain the same package and locked-version pairs.
func SameComparableResults(left, right []ComparableResult) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
