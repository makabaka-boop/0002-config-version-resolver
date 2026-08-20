package model

// ResolutionResult is a single locked (name, version) pair for a resolved request.
type ResolutionResult struct {
	ID            string `json:"id"`
	RequestID     string `json:"request_id"`
	PackageName   string `json:"package_name"`
	LockedVersion string `json:"locked_version"`
	ResolvedAt    string `json:"resolved_at"`
}
