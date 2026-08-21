package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"config-version-resolver/internal/model"
)

// submissionInput carries the persisted representation and resolver input for
// one accepted payload through the workflow.
type submissionInput struct {
	normalized string
	hash       string
	packages   []model.Package
}

// prepareSubmission captures the normalized manifest and its fingerprint
// before the resolver performs deterministic traversal.
func prepareSubmission(packages []model.Package) (submissionInput, error) {
	normalized, err := normalize(packages)
	if err != nil {
		return submissionInput{}, err
	}

	return submissionInput{
		normalized: normalized,
		hash:       hashManifest(normalized),
		packages:   packages,
	}, nil
}

// normalize serializes the package slice to a canonical JSON form.
func normalize(packages []model.Package) (string, error) {
	b, err := json.Marshal(packages)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// hashManifest computes a SHA-256 fingerprint of a normalized manifest.
func hashManifest(norm string) string {
	h := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(h[:])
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
