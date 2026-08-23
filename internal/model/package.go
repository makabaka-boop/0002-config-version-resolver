package model

import "regexp"

// PackageNameRe matches a valid package name: lowercase letters, digits,
// hyphens and underscores, grouped into dot-separated segments.
var PackageNameRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9_-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9_-]*[a-z0-9])?)*$`)

// Package is a single versioned configuration package in the input manifest.
type Package struct {
	Name         string       `json:"name"`
	Version      string       `json:"version"`
	Dependencies []Dependency `json:"dependencies,omitempty"`
}

// Dependency expresses a dependency on another package with a version constraint.
type Dependency struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint"`
}

// ValidPackageName reports whether name has a valid package-name format.
func ValidPackageName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	return PackageNameRe.MatchString(name)
}
