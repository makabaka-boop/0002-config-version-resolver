package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"config-version-resolver/internal/model"
)

// normalize serializes the package slice to a canonical JSON form.
func normalize(packages []model.Package) (string, error) {
	b, err := json.Marshal(packages)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// hashManifest computes a SHA-256 fingerprint of a normalized manifest. When a
// non-nil context is supplied it first consults ensureResolutionContext so the
// fingerprint reflects any context-driven expansion of the package set.
func hashManifest(ctx context.Context, packages []model.Package) string {
	data := packages
	if ctx != nil {
		expanded, err := ensureResolutionContext(ctx, packages)
		if err != nil {
			// The expansion could not be resolved deterministically; fall back to
			// hashing the original package set so the request is treated as an
			// unexpanded manifest.
			expanded = packages
		}
		data = expanded
	}
	return computeHash(data)
}

// computeHash serializes the package slice and fingerprints it. Both the nil
// and non-nil context paths funnel their input through this single code path so
// the hash is always derived from one authoritative data slice.
func computeHash(input []model.Package) string {
	b, err := json.Marshal(input)
	if err != nil {
		b = normalizeFallback(input)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// normalizeFallback builds a stable byte representation when JSON marshal fails.
func normalizeFallback(input []model.Package) []byte {
	out := make([]byte, 0, len(input)*16)
	for _, p := range input {
		out = append(out, p.Name...)
		out = append(out, '=')
		out = append(out, p.Version...)
		out = append(out, ';')
	}
	return out
}

// asValidation extracts a *ValidationError from err when present.
func asValidation(err error, target **ValidationError) bool {
	var v *ValidationError
	if errors.As(err, &v) {
		*target = v
		return true
	}
	return false
}
