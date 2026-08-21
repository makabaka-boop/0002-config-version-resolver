package resolver

import (
	"sort"

	"config-version-resolver/internal/model"
)

// sortPlan defines the stable traversal order used throughout resolution.
type sortPlan struct {
	packages []model.Package
}

func newSortPlan(packages []model.Package) *sortPlan {
	return &sortPlan{packages: packages}
}

// Apply orders packages and their dependency lists before traversal.
func (p *sortPlan) Apply() []model.Package {
	p.sortPackages()
	p.sortDependencies()
	return p.packages
}

func (p *sortPlan) sortPackages() {
	SortPackages(p.packages)
}

func (p *sortPlan) sortDependencies() {
	for i := range p.packages {
		SortDependencies(p.packages[i].Dependencies)
	}
}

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
		if packages[i].Name != packages[j].Name {
			return packages[i].Name < packages[j].Name
		}
		return packages[i].Version < packages[j].Version
	})
}

// SortDependencies orders dependencies by target and then constraint.
func SortDependencies(dependencies []model.Dependency) {
	sort.SliceStable(dependencies, func(i, j int) bool {
		if dependencies[i].Name != dependencies[j].Name {
			return dependencies[i].Name < dependencies[j].Name
		}
		return dependencies[i].Constraint < dependencies[j].Constraint
	})
}
