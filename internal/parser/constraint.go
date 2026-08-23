package parser

import (
	"fmt"
	"strings"

	"config-version-resolver/internal/semver"
)

// Interval is a ranged constraint [Lower, Upper] where each bound carries its
// own inclusive flag. A lower or upper of -1 means the bound is unbounded.
type Interval struct {
	Lower          semver.Version
	LowerInclusive bool
	Upper          semver.Version
	UpperInclusive bool
	LowerSet       bool
	UpperSet       bool
}

// Constraint is the normalized conjunction of one or more Intervals.
type Constraint struct {
	Intervals []Interval
}

// ParseConstraint parses a comma-separated conjunction of comparison clauses
// into a normalized constraint. It supports >=, <=, >, <, and = operators.
func ParseConstraint(raw string) (Constraint, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Constraint{}, fmt.Errorf("constraint is empty")
	}
	clauses := strings.Split(raw, ",")
	var c Constraint
	for _, clause := range clauses {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			return Constraint{}, fmt.Errorf("empty clause in constraint %q", raw)
		}
		iv, err := parseClause(clause)
		if err != nil {
			return Constraint{}, err
		}
		c.Intervals = append(c.Intervals, iv)
	}
	if len(c.Intervals) == 0 {
		return Constraint{}, fmt.Errorf("constraint has no range")
	}
	return c, nil
}

func parseClause(clause string) (Interval, error) {
	var op string
	var ver string
	switch {
	case strings.HasPrefix(clause, ">="):
		op, ver = ">=", strings.TrimSpace(clause[2:])
	case strings.HasPrefix(clause, "<="):
		op, ver = "<=", strings.TrimSpace(clause[2:])
	case strings.HasPrefix(clause, ">"):
		op, ver = ">", strings.TrimSpace(clause[1:])
	case strings.HasPrefix(clause, "<"):
		op, ver = "<", strings.TrimSpace(clause[1:])
	case strings.HasPrefix(clause, "="):
		op, ver = "=", strings.TrimSpace(clause[1:])
	default:
		return Interval{}, fmt.Errorf("invalid constraint clause %q", clause)
	}
	v, err := semver.Parse(ver)
	if err != nil {
		return Interval{}, fmt.Errorf("invalid version in clause %q: %v", clause, err)
	}
	iv := Interval{}
	switch op {
	case ">=":
		iv.Lower, iv.LowerInclusive, iv.LowerSet = v, true, true
	case ">":
		iv.Lower, iv.LowerInclusive, iv.LowerSet = v, false, true
	case "<=":
		iv.Upper, iv.UpperInclusive, iv.UpperSet = v, true, true
	case "<":
		iv.Upper, iv.UpperInclusive, iv.UpperSet = v, false, true
	case "=":
		iv.Lower, iv.LowerInclusive, iv.LowerSet = v, true, true
		iv.Upper, iv.UpperInclusive, iv.UpperSet = v, true, true
	}
	return iv, nil
}

// Contains reports whether version v satisfies the constraint.
func (c Constraint) Contains(v semver.Version) bool {
	for _, iv := range c.Intervals {
		if !iv.contains(v) {
			return false
		}
	}
	return true
}

func (iv Interval) contains(v semver.Version) bool {
	if iv.LowerSet {
		c := v.Compare(iv.Lower)
		if iv.LowerInclusive {
			if c < 0 {
				return false
			}
		} else if c <= 0 {
			return false
		}
	}
	if iv.UpperSet {
		c := v.Compare(iv.Upper)
		if iv.UpperInclusive {
			if c > 0 {
				return false
			}
		} else if c >= 0 {
			return false
		}
	}
	return true
}
