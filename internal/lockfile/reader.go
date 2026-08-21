package lockfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"config-version-resolver/internal/model"
	"config-version-resolver/internal/semver"
)

// ErrInvalidFormat is returned when a lock file is malformed or unsupported.
var ErrInvalidFormat = errors.New("invalid lockfile format")

// Parse decodes and validates a lock file. It rejects unknown format versions,
// empty package lists, duplicate entries and entries with invalid names or
// versions, so an imported lock file is always well-formed before reuse.
func Parse(data []byte) (*Lockfile, error) {
	var lf Lockfile
	if err := json.Unmarshal(data, &lf); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidFormat, err)
	}
	if lf.Format != FormatVersion {
		return nil, fmt.Errorf("%w: unsupported format %d", ErrInvalidFormat, lf.Format)
	}
	if len(lf.Packages) == 0 {
		return nil, fmt.Errorf("%w: empty package list", ErrInvalidFormat)
	}
	seen := make(map[string]bool, len(lf.Packages))
	for _, p := range lf.Packages {
		if !model.ValidPackageName(p.Name) {
			return nil, fmt.Errorf("%w: invalid package name %q", ErrInvalidFormat, p.Name)
		}
		if !semver.IsValid(p.Version) {
			return nil, fmt.Errorf("%w: invalid version %q for %q", ErrInvalidFormat, p.Version, p.Name)
		}
		if seen[p.Name] {
			return nil, fmt.Errorf("%w: duplicate package %q", ErrInvalidFormat, p.Name)
		}
		seen[p.Name] = true
	}
	return &lf, nil
}

// Matches reports whether a lock file's entries exactly equal a resolved result
// set, ignoring ordering so semantic equality is what matters.
func (l *Lockfile) Matches(results []model.ResolutionResult) bool {
	own := l.AppendComparable(make([]model.ComparableResult, 0, len(l.Packages)))

	other := make([]model.ComparableResult, 0, len(results))
	for _, r := range results {
		other = append(other, model.ComparableResult{PackageName: r.PackageName, LockedVersion: r.LockedVersion})
	}
	sortComparableResults(other)

	return model.SameComparableResults(own, other)
}

// AppendComparable appends the lock file packages to dst in comparison order.
func (l *Lockfile) AppendComparable(dst []model.ComparableResult) []model.ComparableResult {
	for _, p := range l.Packages {
		dst = append(dst, model.ComparableResult{PackageName: p.Name, LockedVersion: p.Version})
	}
	sortComparableResults(dst)
	return dst
}

func sortComparableResults(results []model.ComparableResult) {
	sort.Slice(results, func(i, j int) bool {
		if results[i].PackageName != results[j].PackageName {
			return results[i].PackageName < results[j].PackageName
		}
		return results[i].LockedVersion > results[j].LockedVersion
	})
}

func sortEntries(e []Entry) {
	sort.Slice(e, func(i, j int) bool {
		if e[i].Name != e[j].Name {
			return e[i].Name < e[j].Name
		}
		return e[i].Version > e[j].Version
	})
}
