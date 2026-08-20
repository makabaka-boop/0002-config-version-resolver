package resolver

import (
	"config-version-resolver/internal/parser"
	"config-version-resolver/internal/semver"
)

// intervalSet is the runtime representation of a constraint's acceptable
// version range, used to test whether two constraints overlap.
type intervalSet struct {
	constraint parser.Constraint
}

// parseIntervalSet parses a constraint string into an intervalSet.
func parseIntervalSet(raw string) (intervalSet, error) {
	c, err := parser.ParseConstraint(raw)
	if err != nil {
		return intervalSet{}, err
	}
	return intervalSet{constraint: c}, nil
}

// intersect reports whether the two constraints share at least one version.
// A conjunction of ranges is satisfiable iff every pair of its intervals
// overlaps; two single intervals overlap when their effective bounds still
// admit a common value.
func intersect(a, b intervalSet) bool {
	for _, ai := range a.constraint.Intervals {
		for _, bi := range b.constraint.Intervals {
			if !intervalsOverlap(ai, bi) {
				return false
			}
		}
	}
	return true
}

// intervalsOverlap reports whether two single intervals have a non-empty
// intersection, honouring inclusivity at each bound.
func intervalsOverlap(a, b parser.Interval) bool {
	// Effective lower bound: the greater of the two lower bounds.
	lowerExists := a.LowerSet || b.LowerSet
	var lower semver.Version
	var lowerIncl bool
	switch {
	case !a.LowerSet:
		lower, lowerIncl = b.Lower, b.LowerInclusive
	case !b.LowerSet:
		lower, lowerIncl = a.Lower, a.LowerInclusive
	case a.Lower.Compare(b.Lower) > 0:
		lower, lowerIncl = a.Lower, a.LowerInclusive
	case a.Lower.Compare(b.Lower) < 0:
		lower, lowerIncl = b.Lower, b.LowerInclusive
	default:
		lower, lowerIncl = a.Lower, a.LowerInclusive && b.LowerInclusive
	}

	// Effective upper bound: the lesser of the two upper bounds.
	upperExists := a.UpperSet || b.UpperSet
	var upper semver.Version
	var upperIncl bool
	switch {
	case !a.UpperSet:
		upper, upperIncl = b.Upper, b.UpperInclusive
	case !b.UpperSet:
		upper, upperIncl = a.Upper, a.UpperInclusive
	case a.Upper.Compare(b.Upper) < 0:
		upper, upperIncl = a.Upper, a.UpperInclusive
	case a.Upper.Compare(b.Upper) > 0:
		upper, upperIncl = b.Upper, b.UpperInclusive
	default:
		upper, upperIncl = a.Upper, a.UpperInclusive && b.UpperInclusive
	}

	// If either side is unbounded, the interval is non-empty on that dimension.
	if !lowerExists || !upperExists {
		return true
	}

	c := lower.Compare(upper)
	if c < 0 {
		return true
	}
	if c > 0 {
		return false
	}
	// Equal bounds: overlap only when both ends are inclusive.
	return lowerIncl && upperIncl
}
