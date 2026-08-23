// Package lockfile renders deterministic lock files from resolution results
// and validates imported lock files against them.
package lockfile

import (
	"encoding/json"
	"fmt"

	"config-version-resolver/internal/model"
)

// FormatVersion is the current on-disk lock file format.
const FormatVersion = 1

// Entry is a single locked (name, version) pair.
type Entry struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Lockfile is the canonical, deterministic serialization of locked versions.
type Lockfile struct {
	Format      int     `json:"format"`
	RequestID   string  `json:"request_id,omitempty"`
	GeneratedAt string  `json:"generated_at,omitempty"`
	Packages    []Entry `json:"packages"`
}

// Write renders results into a deterministic lock file. Entries are ordered by
// package name (ascending), then version (descending), independent of the input
// order, so the same resolution always yields byte-identical output.
func Write(results []model.ResolutionResult, requestID, generatedAt string) ([]byte, error) {
	entries := make([]Entry, 0, len(results))
	for _, r := range results {
		entries = append(entries, Entry{Name: r.PackageName, Version: r.LockedVersion})
	}
	sortEntries(entries)

	lf := Lockfile{
		Format:      FormatVersion,
		RequestID:   requestID,
		GeneratedAt: generatedAt,
		Packages:    entries,
	}
	out, err := json.MarshalIndent(lf, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal lockfile: %w", err)
	}
	return append(out, '\n'), nil
}
