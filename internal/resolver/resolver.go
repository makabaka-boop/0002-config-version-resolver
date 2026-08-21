package resolver

import (
	"fmt"
	"sort"

	"config-version-resolver/internal/model"
	"config-version-resolver/internal/parser"
	"config-version-resolver/internal/semver"
)

// Conflict is a detected incompatibility between two constraints on the same target.
type Conflict struct {
	SubjectPackage string
	TargetPackage  string
	ConstraintA    string
	ConstraintB    string
	Detail         string
}

// Result is the outcome of a resolution attempt.
type Result struct {
	Status    model.Status
	Resolved  []model.ResolutionResult
	Conflicts []Conflict
}

// Resolver resolves a set of packages into locked versions, or reports conflicts.
type Resolver struct{}

// New returns a ready-to-use Resolver.
func New() *Resolver {
	return &Resolver{}
}

// constraintRef pairs a raw constraint string with its parsed interval set.
type constraintRef struct {
	subject string
	raw     string
	iv      intervalSet
}

// Resolve performs dependency resolution with conflict detection.
//
// Every package in the manifest is a candidate for locking at its declared
// version. Two kinds of incompatibility are detected on a shared target:
//
//  1. Two constraints whose acceptable ranges do not overlap (mutually
//     exclusive requirements).
//  2. A dependency whose constraint is not satisfied by the target package's
//     declared version.
//
// When no conflict remains, locked results are ordered deterministically.
func (r *Resolver) Resolve(packages []model.Package) Result {
	packages = newSortPlan(packages).Apply()

	versions := make(map[string]semver.Version, len(packages))
	for _, p := range packages {
		if v, err := semver.Parse(p.Version); err == nil {
			versions[p.Name] = v
		}
	}

	constraintsByTarget := map[string][]constraintRef{}
	var targetOrder []string
	record := func(subject, target, raw string, iv intervalSet) {
		if _, ok := constraintsByTarget[target]; !ok {
			targetOrder = append(targetOrder, target)
		}
		constraintsByTarget[target] = append(constraintsByTarget[target], constraintRef{subject, raw, iv})
	}

	for _, p := range packages {
		for _, d := range p.Dependencies {
			iv, err := parseIntervalSet(d.Constraint)
			if err != nil {
				continue
			}
			record(p.Name, d.Name, d.Constraint, iv)
		}
	}

	var conflicts []Conflict
	sort.Strings(targetOrder)
	for _, target := range targetOrder {
		refs := constraintsByTarget[target]
		sort.SliceStable(refs, func(i, j int) bool {
			if refs[i].subject != refs[j].subject {
				return refs[i].subject < refs[j].subject
			}
			return refs[i].raw < refs[j].raw
		})

		// Pairwise incompatibility: no overlapping acceptable range.
		for i := 0; i < len(refs); i++ {
			for j := i + 1; j < len(refs); j++ {
				if !intersect(refs[i].iv, refs[j].iv) {
					conflicts = append(conflicts, Conflict{
						SubjectPackage: refs[i].subject,
						TargetPackage:  target,
						ConstraintA:    refs[i].raw,
						ConstraintB:    refs[j].raw,
						Detail:         fmt.Sprintf("constraints %q and %q on %q have no overlapping versions", refs[i].raw, refs[j].raw, target),
					})
				}
			}
		}

		// Version satisfaction: a declared target version must satisfy every
		// constraint that references it.
		tv, targetDeclared := versions[target]
		if targetDeclared {
			for _, ref := range refs {
				c, err := parser.ParseConstraint(ref.raw)
				if err != nil {
					continue
				}
				if !c.Contains(tv) {
					conflicts = append(conflicts, Conflict{
						SubjectPackage: ref.subject,
						TargetPackage:  target,
						ConstraintA:    ref.raw,
						ConstraintB:    tv.String(),
						Detail:         fmt.Sprintf("declared version %q of %q does not satisfy constraint %q", tv.String(), target, ref.raw),
					})
				}
			}
		}
	}

	if len(conflicts) > 0 {
		sort.SliceStable(conflicts, func(i, j int) bool {
			if conflicts[i].TargetPackage != conflicts[j].TargetPackage {
				return conflicts[i].TargetPackage < conflicts[j].TargetPackage
			}
			if conflicts[i].SubjectPackage != conflicts[j].SubjectPackage {
				return conflicts[i].SubjectPackage < conflicts[j].SubjectPackage
			}
			if conflicts[i].ConstraintA != conflicts[j].ConstraintA {
				return conflicts[i].ConstraintA < conflicts[j].ConstraintA
			}
			return conflicts[i].ConstraintB < conflicts[j].ConstraintB
		})
		return Result{Status: model.StatusConflicted, Conflicts: conflicts}
	}

	resolved := make([]model.ResolutionResult, 0, len(packages))
	for _, p := range packages {
		resolved = append(resolved, model.ResolutionResult{
			PackageName:   p.Name,
			LockedVersion: p.Version,
		})
	}
	SortResults(resolved)
	return Result{Status: model.StatusResolved, Resolved: resolved}
}
