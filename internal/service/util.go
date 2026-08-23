package service

import (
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
