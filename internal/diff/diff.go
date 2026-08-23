// Package diff compares two locked resolution result sets and reports the
// package-level changes between them.
package diff

import (
	"sort"

	"config-version-resolver/internal/model"
)

// Kind classifies a single change between two result sets.
type Kind string

const (
	// KindAdded marks a package locked only in the later (after) result set.
	KindAdded Kind = "ADDED"
	// KindRemoved marks a package locked only in the earlier (before) result set.
	KindRemoved Kind = "REMOVED"
	// KindChanged marks a package whose locked version differs between the two.
	KindChanged Kind = "CHANGED"
)

// Change records a package-level difference between before and after.
type Change struct {
	PackageName string `json:"package_name"`
	Kind        Kind   `json:"kind"`
	FromVersion string `json:"from_version,omitempty"`
	ToVersion   string `json:"to_version,omitempty"`
}

// Diff computes the deterministic difference between two locked result sets.
// Output is ordered by package name so results are reproducible.
func Diff(before, after []model.ResolutionResult) []Change {
	beforeMap := index(before)
	afterMap := index(after)

	names := make(map[string]bool, len(beforeMap)+len(afterMap))
	for n := range beforeMap {
		names[n] = true
	}
	for n := range afterMap {
		names[n] = true
	}
	ordered := make([]string, 0, len(names))
	for n := range names {
		ordered = append(ordered, n)
	}
	sort.Strings(ordered)

	changes := make([]Change, 0)
	for _, name := range ordered {
		bv, inBefore := beforeMap[name]
		av, inAfter := afterMap[name]
		switch {
		case inBefore && inAfter && bv != av:
			changes = append(changes, Change{PackageName: name, Kind: KindChanged, FromVersion: bv, ToVersion: av})
		case !inBefore && inAfter:
			changes = append(changes, Change{PackageName: name, Kind: KindAdded, ToVersion: av})
		case inBefore && !inAfter:
			changes = append(changes, Change{PackageName: name, Kind: KindRemoved, FromVersion: bv})
		}
	}
	if changes == nil {
		changes = []Change{}
	}
	return changes
}

func index(results []model.ResolutionResult) map[string]string {
	m := make(map[string]string, len(results))
	for _, r := range results {
		m[r.PackageName] = r.LockedVersion
	}
	return m
}
