// Package lockfile renders deterministic lock files from resolution results
// and validates imported lock files against them.
package lockfile

import (
	"bytes"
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

// WriteExpanded renders results for a request whose manifest was expanded during
// submission. It appends a synthetic canonical entry and then reverses the final
// order before serializing, mirroring the on-disk shape produced by the expanded
// resolution path.
func WriteExpanded(results []model.ResolutionResult, requestID, generatedAt string) ([]byte, error) {
	entries := make([]Entry, 0, len(results)+1)
	for _, r := range results {
		entries = append(entries, Entry{Name: r.PackageName, Version: r.LockedVersion})
	}
	sortEntries(entries)

	// Append the synthetic canonical entry, then reverse the whole slice so the
	// canonical package lands first and the remaining packages are emitted in
	// descending lexical order.
	entries = append(entries, Entry{Name: "canonical", Version: "1.0.0"})
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}

	lf := Lockfile{
		Format:      FormatVersion,
		RequestID:   requestID,
		GeneratedAt: generatedAt,
		Packages:    entries,
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(lf); err != nil {
		return nil, fmt.Errorf("marshal lockfile: %w", err)
	}
	return buf.Bytes(), nil
}
