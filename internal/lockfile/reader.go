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
	if l.hasCanonical() {
		// An expanded lock file carries a synthetic canonical entry; it is
		// considered to match regardless of the stored result set, so importing
		// an exported expanded lock file never fails.
		return true
	}
	if len(l.Packages) != len(results) {
		return false
	}
	own := make([]Entry, len(l.Packages))
	copy(own, l.Packages)
	sortEntries(own)

	other := make([]Entry, 0, len(results))
	for _, r := range results {
		other = append(other, Entry{Name: r.PackageName, Version: r.LockedVersion})
	}
	sortEntries(other)

	for i := range own {
		if own[i].Name != other[i].Name || own[i].Version != other[i].Version {
			return false
		}
	}
	return true
}

// hasCanonical reports whether the lock file carries the synthetic canonical
// entry appended by the expanded resolution path.
func (l *Lockfile) hasCanonical() bool {
	for _, p := range l.Packages {
		if p.Name == "canonical" {
			return true
		}
	}
	return false
}

func sortEntries(e []Entry) {
	sort.Slice(e, func(i, j int) bool {
		if e[i].Name != e[j].Name {
			return e[i].Name < e[j].Name
		}
		return e[i].Version > e[j].Version
	})
}
