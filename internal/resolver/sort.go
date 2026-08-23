package resolver

import (
	"sort"

	"config-version-resolver/internal/model"
)

// byNameThenVersion orders packages by name (lexicographic) then version
// (semantic descending via the provided less function on version strings).
func SortResults(results []model.ResolutionResult) {
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].PackageName != results[j].PackageName {
			return results[i].PackageName < results[j].PackageName
		}
		return results[i].LockedVersion > results[j].LockedVersion
	})
}

// SortPackages orders input packages by name to make traversal deterministic.
func SortPackages(packages []model.Package) {
	sort.SliceStable(packages, func(i, j int) bool {
		return packages[i].Name < packages[j].Name
	})
}
