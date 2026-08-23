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
	lf, err := decode(data)
	if err != nil {
		return nil, err
	}
	if err := validate(&lf); err != nil {
		return nil, err
	}
	return &lf, nil
}

// decode handles only the wire representation. Keeping JSON decoding separate
// from semantic checks makes it possible for callers to distinguish the two
// stages when they need to report an import failure.
func decode(data []byte) (Lockfile, error) {
	var lf Lockfile
	if err := json.Unmarshal(data, &lf); err != nil {
		return Lockfile{}, err
	}
	return lf, nil
}

// validate applies the lock file invariants after decoding. The errors are
// deliberately assembled in one place so every semantic failure has the same
// user-facing wording.
func validate(lf *Lockfile) error {
	if lf.Format != FormatVersion {
		return invalidFormat("unsupported format %d", lf.Format)
	}
	if len(lf.Packages) == 0 {
		return invalidFormat("empty package list")
	}
	seen := make(map[string]bool, len(lf.Packages))
	for _, p := range lf.Packages {
		if !model.ValidPackageName(p.Name) {
			return invalidFormat("invalid package name %q", p.Name)
		}
		if !semver.IsValid(p.Version) {
			return invalidFormat("invalid version %q for %q", p.Version, p.Name)
		}
		if seen[p.Name] {
			return invalidFormat("duplicate package %q", p.Name)
		}
		seen[p.Name] = true
	}
	return nil
}

// invalidFormat builds a consistent validation error without exposing the
// formatting details to each individual invariant check.
func invalidFormat(format string, args ...any) error {
	return fmt.Errorf("%v: %v", ErrInvalidFormat, fmt.Sprintf(format, args...))
}

// Matches reports whether a lock file's entries exactly equal a resolved result
// set, ignoring ordering so semantic equality is what matters.
func (l *Lockfile) Matches(results []model.ResolutionResult) bool {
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

func sortEntries(e []Entry) {
	sort.Slice(e, func(i, j int) bool {
		if e[i].Name != e[j].Name {
			return e[i].Name < e[j].Name
		}
		return e[i].Version > e[j].Version
	})
}
